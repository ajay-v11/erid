package core

import (
	"bytes"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newTestBox(t *testing.T) *Box {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	b, err := NewBox(key)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBoxRoundTrip(t *testing.T) {
	b := newTestBox(t)
	secret := []byte(rand.Text())
	sealed, err := b.Seal("purpose", secret)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, secret) {
		t.Fatal("sealed value contains the plaintext")
	}
	again, _ := b.Seal("purpose", secret)
	if bytes.Equal(sealed, again) {
		t.Fatal("two seals of the same value are identical (nonce reuse)")
	}
	got, err := b.Open("purpose", sealed)
	if err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("open: %q %v", got, err)
	}
	if _, err := b.Open("other", sealed); err == nil {
		t.Fatal("opened with the wrong purpose")
	}
	if _, err := newTestBox(t).Open("purpose", sealed); err == nil {
		t.Fatal("opened with the wrong key")
	}
	tampered := append([]byte{}, sealed...)
	tampered[len(tampered)-1] ^= 1
	if _, err := b.Open("purpose", tampered); err == nil {
		t.Fatal("opened a tampered value")
	}
	if _, err := b.Open("purpose", []byte("plain:x")); err == nil {
		t.Fatal("opened garbage")
	}
}

func TestMasterKeyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "etc", "master.key")
	if _, err := LoadBox(path); !errors.Is(err, ErrNoMasterKey) {
		t.Fatalf("missing file: %v", err)
	}
	if err := WriteMasterKey(path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("mode %v %v", info.Mode(), err)
	}
	before, _ := os.ReadFile(path)
	if err := WriteMasterKey(path); err == nil {
		t.Fatal("overwrote an existing key")
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Fatal("key changed")
	}
	b, err := LoadBox(path)
	if err != nil {
		t.Fatal(err)
	}
	sealed, _ := b.Seal("p", []byte("x"))
	b2, _ := LoadBox(path)
	if got, err := b2.Open("p", sealed); err != nil || string(got) != "x" {
		t.Fatal("reloaded key can't open")
	}
	bad := filepath.Join(t.TempDir(), "bad.key")
	os.WriteFile(bad, []byte("not base64 at all"), 0o600)
	if _, err := LoadBox(bad); err == nil || bytes.Contains([]byte(err.Error()), []byte("not base64")) {
		t.Fatalf("bad key: %v", err)
	}
}
