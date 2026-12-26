package smime

import (
	"errors"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	crypt32        = windows.NewLazySystemDLL("crypt32.dll")
	verifyMessage  = crypt32.NewProc("CryptVerifyMessageSignature")
	verifySeparate = crypt32.NewProc("CryptVerifyDetachedMessageSignature")
	decryptMessage = crypt32.NewProc("CryptDecryptMessage")
)

const encoding = windows.X509_ASN_ENCODING | windows.PKCS_7_ASN_ENCODING

type verifyPara struct {
	size, encoding uint32
	provider       uintptr
	getCert, arg   uintptr
}

type decryptPara struct {
	size, encoding, count uint32
	stores                *windows.Handle
	flags                 uint32
}

// openStore opens the user's own certificates, for reading only. Tests use another store.
var openStore = func() (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString("MY")
	if err != nil {
		return 0, err
	}
	return windows.CertOpenStore(windows.CERT_STORE_PROV_SYSTEM_W, 0, 0,
		windows.CERT_SYSTEM_STORE_CURRENT_USER|windows.CERT_STORE_READONLY_FLAG, uintptr(unsafe.Pointer(name)))
}

func open(b []byte) ([]byte, error) {
	store, err := openStore()
	if err != nil {
		return nil, err
	}
	defer windows.CertCloseStore(store, 0)
	para := decryptPara{encoding: encoding, count: 1, stores: &store}
	para.size = uint32(unsafe.Sizeof(para))
	size := uint32(len(b)) // the content is never longer than the encrypted message
	out := make([]byte, size+1)
	ok, _, callErr := decryptMessage.Call(uintptr(unsafe.Pointer(&para)), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)),
		uintptr(unsafe.Pointer(&out[0])), uintptr(unsafe.Pointer(&size)), 0)
	runtime.KeepAlive(&store)
	if ok != 0 {
		return out[:size], nil
	}
	if errors.Is(callErr, windows.Errno(0x8009200C)) || errors.Is(callErr, windows.Errno(0x8009100E)) || errors.Is(callErr, windows.Errno(0x8009200B)) {
		return nil, errNoKey // no certificate, no matching recipient, or no private key
	}
	return nil, errors.New("Windows could not decrypt it")
}

func verify(b []byte) (signer, error) {
	if len(b) == 0 {
		return signer{}, errDamaged
	}
	return check(func(para *verifyPara, cert **windows.CertContext) (uintptr, error) {
		ok, _, err := verifyMessage.Call(uintptr(unsafe.Pointer(para)), 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0, 0, uintptr(unsafe.Pointer(cert)))
		return ok, err
	})
}

func verifyDetached(signature, text []byte) (signer, error) {
	if len(signature) == 0 || len(text) == 0 {
		return signer{}, errDamaged
	}
	return check(func(para *verifyPara, cert **windows.CertContext) (uintptr, error) {
		part, size := &text[0], uint32(len(text))
		ok, _, err := verifySeparate.Call(uintptr(unsafe.Pointer(para)), 0, uintptr(unsafe.Pointer(&signature[0])), uintptr(len(signature)), 1,
			uintptr(unsafe.Pointer(&part)), uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(cert)))
		return ok, err
	})
}

func check(call func(*verifyPara, **windows.CertContext) (uintptr, error)) (signer, error) {
	para := verifyPara{encoding: encoding}
	para.size = uint32(unsafe.Sizeof(para))
	var cert *windows.CertContext
	ok, err := call(&para, &cert)
	if cert != nil {
		defer windows.CertFreeCertificateContext(cert)
	}
	if ok == 0 {
		if errors.Is(err, windows.Errno(0x80091007)) || errors.Is(err, windows.Errno(0x80090006)) {
			return signer{}, errChanged // the hash or the signature does not match
		}
		return signer{}, errors.New("Windows could not check the signature")
	}
	if cert == nil {
		return signer{}, errors.New("the signature holds no certificate")
	}
	return signer{name: certName(cert, windows.CERT_NAME_SIMPLE_DISPLAY_TYPE), email: certName(cert, windows.CERT_NAME_EMAIL_TYPE), trust: trust(cert)}, nil
}

func certName(cert *windows.CertContext, kind uint32) string {
	n := windows.CertGetNameString(cert, kind, 0, nil, nil, 0)
	if n <= 1 {
		return ""
	}
	b := make([]uint16, n)
	windows.CertGetNameString(cert, kind, 0, nil, &b[0], n)
	return windows.UTF16ToString(b)
}

// trust checks a certificate with what is on this PC. The flags keep Windows from asking the
// network for anything, so a certificate that was withdrawn can't be recognised.
func trust(cert *windows.CertContext) string {
	const (
		cacheOnly      = 0x4
		noRootUpdate   = 0x100
		noAIA          = 0x2000
		notTimeValid   = 0x1
		offlineAllowed = notTimeValid // an old email was signed with a certificate that has expired since
	)
	para := windows.CertChainPara{}
	para.Size = uint32(unsafe.Sizeof(para))
	var chain *windows.CertChainContext
	err := windows.CertGetCertificateChain(0, cert, nil, cert.Store, &para, cacheOnly|noRootUpdate|noAIA, 0, &chain)
	if err != nil {
		return "Windows could not check who issued the certificate."
	}
	defer windows.CertFreeCertificateChain(chain)
	if chain.TrustStatus.ErrorStatus&^offlineAllowed != 0 {
		return "The email was not changed, but this PC does not trust the certificate it was signed with."
	}
	return ""
}
