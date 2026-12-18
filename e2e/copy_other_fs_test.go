//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestADownloadCopyCrossesNoMountBelowItsPlace(t *testing.T) {
	e := startEmu(t)
	docs := e.Mkdir(e.Root(), "Docs")
	e.WriteFile(e.Mkdir(docs, "other"), "b.txt", []byte("b"))
	e.WriteFile(e.Mkdir(docs, "plain"), "c.txt", []byte("c"))
	e.WriteFile(docs, "zlast.txt", []byte("z"))
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, nil)
	other := filepath.Join(place, "other")
	if err := os.Mkdir(other, 0o755); err != nil {
		t.Fatal(err)
	}
	opts := fmt.Sprintf("size=16m,uid=%d,gid=%d", testUID, testGID)
	if err := syscall.Mount("tmpfs", other, "tmpfs", 0, opts); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Unmount(other, syscall.MNT_DETACH) })
	startCopy(t, d, "My Drive/Docs", place)
	waitContent(t, filepath.Join(place, "plain", "c.txt"), "c")
	waitContent(t, filepath.Join(place, "zlast.txt"), "z")

	fast.Sleep(5 * copyEvery)
	if names, err := os.ReadDir(other); err != nil || len(names) != 0 {
		t.Fatalf("the mount below the place holds %v: %v", names, err)
	}
}
