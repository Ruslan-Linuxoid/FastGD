package folderlist_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

func TestAPlaceIsToldThroughTheLinksAboveIt(t *testing.T) {
	t.Parallel()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	held, link := filepath.Join(dir, "real"), filepath.Join(dir, "link")
	if err := os.Mkdir(held, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(held, link); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(held, "docs")
	for asked, want := range map[string]bool{
		target:                              true,
		filepath.Join(link, "docs"):         true,
		held + "/./docs/":                   true,
		filepath.Join(held, "other"):        false,
		filepath.Join(dir, "gone", "docs"):  false,
		filepath.Join(link, "docs", "deep"): false,
	} {
		if got := folderlist.AtPlace(target, asked); got != want {
			t.Errorf("%s asked as %s: %v, want %v", target, asked, got, want)
		}
	}

	if !folderlist.AtPlace(filepath.Join(link, "docs"), filepath.Join(link, "docs")) {
		t.Error("a row kept through a link is not found by its own spelling")
	}
}
