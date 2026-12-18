//go:build e2e

package e2e

import (
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

func TestAFolderMovedToAnotherFolderIsRemovedByItsNewName(t *testing.T) {
	d := newDaemon(t, startEmu(t))
	d.start()
	from, to := d.path("from"), d.path("to")
	for _, p := range []string{from, to, from + "/src"} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var st unix.Stat_t
	for _, p := range []string{from, to, from + "/src/.."} {
		if err := unix.Lstat(p, &st); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Rename(from+"/src", to+"/dst"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{from, to, to + "/dst/.."} {
		if err := unix.Lstat(p, &st); err != nil {
			t.Fatal(err)
		}
	}
	if err := unix.Rmdir(to + "/dst"); err != nil {
		t.Fatalf("rmdir of the moved folder: %v", err)
	}
}
