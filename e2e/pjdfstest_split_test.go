//go:build e2e

package e2e

import (
	"fmt"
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

func splitRenameSticky(t *testing.T, tests, name string) {
	t.Helper()
	whole := filepath.Join(tests, "rename", name)
	b, err := os.ReadFile(whole)
	if err != nil {
		t.Fatal(err)
	}
	const loop = "\nfor type2 in regular fifo block char socket symlink; do\n"
	s := string(b)
	start := strings.Index(s, loop)
	end := strings.Index(s[max(start, 0):], "\ndone\n")
	if strings.Count(s, loop) != 1 || end < 0 {
		t.Fatalf("%s: its loop over the types is not the one this copy knows", whole)
	}
	end += start + len("\ndone\n")
	base := strings.TrimSuffix(name, ".t")
	files := map[string]string{"rest": s[:start+1] + s[end:]}
	for typ := range strings.FieldsSeq("regular fifo block char socket symlink") {
		files[typ] = s[:start] + "\nfor type2 in " + typ + "; do\n" + s[start+len(loop):end]
	}
	for typ, one := range files {
		path := filepath.Join(tests, "rename", fmt.Sprintf("%s-%s.t", base, typ))
		if err := os.WriteFile(path, []byte(one), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(whole); err != nil {
		t.Fatal(err)
	}
}
