package smime

import (
	"os"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/vanam-san/openpst/internal/mail"
)

// useTestKey saves the made-up key in the key storage of this user for the length of the test, as
// Windows decrypts only with saved keys. The user's certificates are not touched.
func useTestKey(t *testing.T, flags uint32) {
	b, err := os.ReadFile("../../testdata/smime/priya.pfx")
	if err != nil {
		t.Fatal(err)
	}
	password, _ := windows.UTF16PtrFromString("test")
	old := openStore
	openStore = func() (windows.Handle, error) {
		store, err := windows.PFXImportCertStore(&windows.CryptDataBlob{Size: uint32(len(b)), Data: unsafe.SliceData(b)}, password, flags)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(remember(t, store))
		return store, nil
	}
	t.Cleanup(func() { openStore = old })
}

type keyInfo struct {
	container, provider *uint16
	kind, flags         uint32
	params              uintptr
	count, spec         uint32
}

// remember notes how to delete the key of the first certificate in a store.
func remember(t *testing.T, store windows.Handle) (forget func()) {
	cert, err := windows.CertEnumCertificatesInStore(store, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CertFreeCertificateContext(cert)
	var size uint32
	property := crypt32.NewProc("CertGetCertificateContextProperty")
	property.Call(uintptr(unsafe.Pointer(cert)), 2, 0, uintptr(unsafe.Pointer(&size))) // CERT_KEY_PROV_INFO_PROP_ID
	if size == 0 {
		t.Fatal("the key was not saved")
	}
	b := make([]uint64, size/8+1)
	property.Call(uintptr(unsafe.Pointer(cert)), 2, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&size)))
	info := (*keyInfo)(unsafe.Pointer(&b[0]))
	container, provider, kind := windows.UTF16PtrToString(info.container), windows.UTF16PtrToString(info.provider), info.kind
	return func() {
		c, _ := windows.UTF16PtrFromString(container)
		p, _ := windows.UTF16PtrFromString(provider)
		if kind != 0 {
			var h windows.Handle
			if err := windows.CryptAcquireContext(&h, c, p, kind, windows.CRYPT_DELETEKEYSET); err != nil {
				t.Errorf("the test key %s is still saved: %v", container, err)
			}
			return
		}
		ncrypt := windows.NewLazySystemDLL("ncrypt.dll")
		var prov, key uintptr
		ncrypt.NewProc("NCryptOpenStorageProvider").Call(uintptr(unsafe.Pointer(&prov)), uintptr(unsafe.Pointer(p)), 0)
		ncrypt.NewProc("NCryptOpenKey").Call(prov, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(c)), 0, 0)
		if r, _, _ := ncrypt.NewProc("NCryptDeleteKey").Call(key, 0); r != 0 {
			t.Errorf("the test key %s is still saved: %#x", container, r)
		}
		ncrypt.NewProc("NCryptFreeObject").Call(prov)
	}
}

func TestWithWindows(t *testing.T) {
	if m := Open(read(t, "encrypted"), true); plan(m) || !strings.Contains(m.Security.Problem, "not on this PC") {
		t.Errorf("without the key: %+v", m.Security)
	}
	t.Run("older storage", func(t *testing.T) { useTestKey(t, 0); withKey(t) })
	t.Run("newer storage", func(t *testing.T) { useTestKey(t, 0x200); withKey(t) }) // PKCS12_ALWAYS_CNG_KSP
}

func withKey(t *testing.T) {
	for _, name := range []string{"detached", "opaque", "encrypted", "both"} {
		m := Open(read(t, name), true)
		if !plan(m) || m.Security.Signed != (name != "encrypted") || m.Security.Encrypted != (name == "encrypted" || name == "both") {
			t.Errorf("%s: %+v %q", name, m.Security, m.Text)
		}
		if m.Security.Signed && (m.Security.Signer != "Priya Nair" || m.Security.Email != "priya@harbour.example" || !strings.Contains(m.Security.Problem, "does not trust")) {
			t.Errorf("%s: %+v", name, m.Security)
		}
	}
	for _, name := range []string{"detached", "opaque"} {
		b, _ := os.ReadFile("../../testdata/smime/" + name + ".eml")
		if name == "opaque" {
			i := len(b) / 4
			if b[i]++; b[i] > 'z' {
				b[i] = 'a'
			}
		} else {
			b = []byte(strings.Replace(string(b), "confidential", "public", 1))
		}
		m, err := mail.Parse(b)
		if err != nil {
			t.Fatal(err)
		}
		if got := Open(m, true); got.Security.Problem == "" || strings.Contains(got.Security.Problem, "not trust") {
			t.Errorf("a changed %s email: %+v", name, got.Security)
		}
	}
}
