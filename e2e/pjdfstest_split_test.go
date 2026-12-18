//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func splitChown00(t *testing.T, tests string) {
	t.Helper()
	whole := filepath.Join(tests, "chown", "00.t")
	b, err := os.ReadFile(whole)
	if err != nil {
		t.Fatal(err)
	}
	const loop = "for type in regular dir fifo block char socket symlink; do\n"
	s := string(b)
	if strings.Count(s, "\n"+loop) != 8 {
		t.Fatalf("%s: its loops over the types are not the 8 this copy knows", whole)
	}
	for typ := range strings.FieldsSeq("regular dir fifo block char socket symlink") {
		one := strings.ReplaceAll(s, "\n"+loop, "\nfor type in "+typ+"; do\n")
		if err := os.WriteFile(filepath.Join(tests, "chown", "00-"+typ+".t"), []byte(one), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(whole); err != nil {
		t.Fatal(err)
	}
}
