package core

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Box seals small secrets (API keys) with the server master key, using
// AES-256-GCM. A sealed value is "v1" + 12-byte nonce + ciphertext. The
// purpose string is bound as additional data, so a value sealed for one use
// can't be opened as another.
type Box struct {
	aead cipher.AEAD
}

// ErrNoMasterKey means the master key file doesn't exist.
var ErrNoMasterKey = errors.New("master key file not found")

var boxVersion = []byte("v1")

// NewBox builds a Box from a 32-byte key.
func NewBox(key []byte) (*Box, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("master key: want 32 bytes, got %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// LoadBox reads the master key file: one line, 32 bytes in standard base64.
// A missing file returns ErrNoMasterKey. Errors never include the key.
func LoadBox(path string) (*Box, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoMasterKey
	}
	if err != nil {
		return nil, fmt.Errorf("master key: %w", err)
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(key) != 32 {
		return nil, errors.New("master key: file must hold 32 bytes in base64")
	}
	return NewBox(key)
}

// WriteMasterKey creates a new random master key file (mode 0640). It
// refuses to overwrite an existing one: losing the key loses every secret
// sealed with it.
func WriteMasterKey(path string) error {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("master key: %w", err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("master key: %s already exists; not overwriting it", path)
	}
	if err != nil {
		return fmt.Errorf("master key: %w", err)
	}
	if _, err := f.WriteString(base64.StdEncoding.EncodeToString(key) + "\n"); err != nil {
		f.Close()
		return fmt.Errorf("master key: %w", err)
	}
	return f.Close()
}

// Seal encrypts plaintext for purpose.
func (b *Box) Seal(purpose string, plaintext []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append(append([]byte{}, boxVersion...), nonce...)
	return b.aead.Seal(out, nonce, plaintext, []byte(purpose)), nil
}

// Open decrypts a value sealed for purpose.
func (b *Box) Open(purpose string, sealed []byte) ([]byte, error) {
	n := len(boxVersion) + b.aead.NonceSize()
	if len(sealed) < n+b.aead.Overhead() || !bytes.HasPrefix(sealed, boxVersion) {
		return nil, errors.New("box: not a sealed value")
	}
	p, err := b.aead.Open(nil, sealed[len(boxVersion):n], sealed[n:], []byte(purpose))
	if err != nil {
		return nil, errors.New("box: can't open (wrong master key or damaged value)")
	}
	return p, nil
}
