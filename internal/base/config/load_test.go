package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestARelativeConfigNamesItsFilesAbsolutely(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "fastgd.toml"), []byte(valid), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	c, err := Load("fastgd.toml")
	if err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]string{
		"the config": c.File, "the seal key": c.SealKey, "the mark of the old list": c.PlacesMoved,
	} {
		if !filepath.IsAbs(got) || filepath.Dir(got) != dir {
			t.Errorf("%s is %q, want an absolute path in %s", name, got, dir)
		}
	}
}
