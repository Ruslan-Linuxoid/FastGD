package encryption_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
)

func TestASealOpensFromAnyPlace(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "key.txt")
	if err := encryption.Generate(path); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("the key has the mode %v, %v", fi.Mode(), err)
	}
	if err := encryption.Generate(path); err == nil {
		t.Fatal("a key was written over a key")
	}
	k, err := encryption.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	requireOpensFromAnyPlace(t, k)
	if _, err := encryption.Load(filepath.Join(t.TempDir(), "none")); !errors.Is(err, encryption.ErrNoKey) {
		t.Fatalf("a key not there: %v", err)
	}
}

func requireOpensFromAnyPlace(t *testing.T, k *encryption.Key) {
	t.Helper()
	open := bytes.Repeat([]byte("0123456789"), 30000)
	var sealed bytes.Buffer
	got, err := k.Seal(&sealed, bytes.NewReader(open))
	if err != nil || got.Size != int64(sealed.Len()) || bytes.Contains(sealed.Bytes(), open[:64]) {
		t.Fatalf("the seal is %+v, %v", got, err)
	}
	r, size, err := k.Open(bytes.NewReader(sealed.Bytes()), int64(sealed.Len()))
	if err != nil || size != int64(len(open)) {
		t.Fatalf("the seal opens to %d bytes, %v", size, err)
	}
	part := make([]byte, 1000)
	if _, err := r.ReadAt(part, 150000); err != nil || !bytes.Equal(part, open[150000:151000]) {
		t.Fatalf("a read from the middle: %v", err)
	}
}

func TestAKeyOthersMayReadIsNotTaken(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "seal.key")
	if err := encryption.Generate(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := encryption.Load(path); err == nil || !strings.Contains(err.Error(), "chmod 600") {
		t.Fatalf("a key of 0644 loads with %v", err)
	}
}
