package encryption

import (
	"path/filepath"
	"testing"
)

func TestAKeylessDaemonTakesOneKey(t *testing.T) {
	t.Parallel()
	p := policyOver(t, dir("docs", "root", true))
	if got := p.RefusedCreate("docs"); got != "docs" {
		t.Fatalf("a new file in the sealed folder without the key: refused by %q, want docs", got)
	}
	first, second := newKey(t), newKey(t)
	if taken, err := Take(p, first.id.String()); !taken || err != nil {
		t.Fatalf("the first key: taken %v, %v", taken, err)
	}
	if taken, err := Take(p, second.id.String()); taken || err != nil {
		t.Fatalf("a key over the key: taken %v, %v", taken, err)
	}
	if got, err := p.Key(); err != nil || got.id.String() != first.id.String() {
		t.Fatalf("the key is not the first: %v", err)
	}
	if _, err := Take(policyOver(t), "not a key"); err == nil {
		t.Fatal("a line that is no key is taken")
	}
	if got := p.RefusedCreate("docs"); got != "" {
		t.Fatalf("a new file in the sealed folder with the key: refused by %q", got)
	}
}

func newKey(t *testing.T) *Key {
	t.Helper()
	path := filepath.Join(t.TempDir(), "seal.key")
	if err := Generate(path); err != nil {
		t.Fatal(err)
	}
	k, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return k
}
