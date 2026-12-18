package daemon

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/fuseserver"
)

func TestADaemonWithoutFUSESaysToInstallIt(t *testing.T) {
	t.Parallel()
	none := func(string) (string, error) { return "", exec.ErrNotFound }
	if err := checkFUSE(none); err == nil || !strings.Contains(err.Error(), "fuse3") {
		t.Fatalf("without FUSE: %v, want a word of fuse3", err)
	}
	for _, there := range fuseserver.Helpers {
		look := func(p string) (string, error) {
			if p == there {
				return "/usr/bin/" + p, nil
			}
			return "", errors.New("not there")
		}
		if err := checkFUSE(look); err != nil {
			t.Errorf("with %s: %v", there, err)
		}
	}
}

func TestTheProgramOfFUSEIsFoundOffThePath(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	fallback := t.TempDir()
	look := func(name string) (string, error) { return fuseserver.LookIn(fallback, name) }
	if err := checkFUSE(look); !errors.Is(err, errNoFUSE) {
		t.Fatalf("with no program of FUSE: %v, want errNoFUSE", err)
	}
	if err := os.WriteFile(filepath.Join(fallback, "fusermount3"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := checkFUSE(look); err != nil {
		t.Fatalf("a program of FUSE in the folder off the path is not found: %v", err)
	}
}

func TestTheDaemonLooksForFUSEInBin(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if p, err := lookFUSE("sh"); err != nil || p != "/bin/sh" {
		t.Fatalf("sh, off the path, is found at %q, %v; want /bin/sh", p, err)
	}
}
