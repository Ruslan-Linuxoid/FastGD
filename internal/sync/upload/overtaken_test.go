package upload

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
)

func TestTheOpenSizeOfASealIsToldByItsLength(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "seal.key")
	if err := encryption.Generate(path); err != nil {
		t.Fatal(err)
	}
	key, err := encryption.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{0, 1, 64 << 10, 64<<10 + 1, 128 << 10} {
		content := bytes.Repeat([]byte{7}, n)
		var seal bytes.Buffer
		if _, err := key.Seal(&seal, bytes.NewReader(content)); err != nil {
			t.Fatal(err)
		}
		requireToldOf(t, seal.Bytes(), content)
	}
}

func requireToldOf(t *testing.T, b, content []byte) {
	t.Helper()
	n := len(content)
	if sealed, open, ok := sealedOpenSize(bytes.NewReader(b), int64(len(b))); !sealed || !ok || open != int64(n) {
		t.Fatalf("a seal of %d bytes is told sealed %v, ok %v, of %d bytes", n, sealed, ok, open)
	}
	if sealed, _, ok := sealedOpenSize(bytes.NewReader(content), int64(n)); sealed || !ok {
		t.Fatalf("open content of %d bytes is told sealed %v, ok %v", n, sealed, ok)
	}

	header, _ := ageHeader(b)
	cut := b[:header+ageNonce+ageTag/2]
	if sealed, _, ok := sealedOpenSize(bytes.NewReader(cut), int64(len(cut))); !sealed || ok {
		t.Fatalf("a seal of %d bytes cut within a tag is told sealed %v, ok %v", n, sealed, ok)
	}
}
