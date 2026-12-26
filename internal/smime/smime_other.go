//go:build !windows

package smime

func verify([]byte) (signer, error)              { return signer{}, errElsewhere }
func verifyDetached(_, _ []byte) (signer, error) { return signer{}, errElsewhere }
func open([]byte) ([]byte, error)                { return nil, errElsewhere }
