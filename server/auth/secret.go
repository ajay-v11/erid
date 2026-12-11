package auth

import (
	"bytes"
	"errors"
)

// SecretBox seals small secrets (the TOTP secret) before they go into the
// database.
//
// Step 1 has no master key yet, so the Service uses PlainBox, which stores
// the secret as-is behind a "plain:" tag. Step 4 brings core's master-key
// crypto: it supplies a SecretBox that encrypts, and whose Open still reads
// "plain:" values so existing rows can be re-sealed.
type SecretBox interface {
	Seal(plaintext []byte) ([]byte, error)
	Open(sealed []byte) ([]byte, error)
}

// PlainBox stores secrets unencrypted. Temporary, until step 4.
type PlainBox struct{}

var plainTag = []byte("plain:")

func (PlainBox) Seal(p []byte) ([]byte, error) {
	return append(append([]byte{}, plainTag...), p...), nil
}

func (PlainBox) Open(s []byte) ([]byte, error) {
	if !bytes.HasPrefix(s, plainTag) {
		return nil, errors.New("secretbox: not a plain value")
	}
	return append([]byte{}, s[len(plainTag):]...), nil
}
