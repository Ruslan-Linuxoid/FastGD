package database

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/schema"
)

var partialWhere = regexp.MustCompile(`(?m)^CREATE INDEX IF NOT EXISTS \w+ ON \w+\([^)]*\) WHERE (.+);$`)

func partialColumns(t *testing.T) []string {
	t.Helper()
	seen := map[string]bool{}
	var cols []string
	for _, m := range partialWhere.FindAllStringSubmatch(schema.SQL, -1) {
		for _, c := range regexp.MustCompile(`([a-z_]+)\s*(?:=|!=|<>)`).FindAllStringSubmatch(m[1], -1) {
			if !seen[c[1]] {
				seen[c[1]] = true
				cols = append(cols, c[1])
			}
		}
	}
	if len(cols) == 0 {
		t.Fatal("the schema has no partial index the test finds")
	}
	return cols
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		up := filepath.Dir(dir)
		if up == dir {
			t.Fatal("no go.mod above the package")
		}
		dir = up
	}
}

func TestNoQueryComparesAColumnOfAPartialIndexWithABareParameter(t *testing.T) {
	t.Parallel()
	cols := strings.Join(partialColumns(t), "|")

	bare := regexp.MustCompile("(?:WHERE|AND|OR|ON|NOT|\\(|`)\\s*(?:\\w+\\.)?(?:" + cols + ")" +
		"\\s*(?:=|!=|<>|IS NOT|IS)\\s*\\?")
	root := moduleRoot(t)
	for _, path := range sources(t, root) {
		text, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(text), "\n") {
			if m := bare.FindString(line); m != "" {
				t.Errorf("%s:%d compares with a bare parameter: %s", path, i+1, m)
			}
		}
	}
}

func sources(t *testing.T, root string) []string {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() && path != root && strings.HasPrefix(d.Name(), ".") {
			return fs.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			rel, err := filepath.Rel(root, path)
			paths = append(paths, rel)
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return paths
}
