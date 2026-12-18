package daemon

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestACacheDirectoryHeldIsRefusedWithItsHolder(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "cache")
	first, err := lockCache(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = lockCache(dir)
	if want := "in use by process " + strconv.Itoa(os.Getpid()); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("a second lock gives %v, want %q", err, want)
	}
	first.Close()
	again, err := lockCache(dir)
	if err != nil {
		t.Fatalf("a lock after the holder let go gives %v", err)
	}
	again.Close()
}

func TestALockFileWithNoHolderKeepsNoLockOut(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, lockName), []byte("4194304\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := lockCache(dir)
	if err != nil {
		t.Fatalf("a lock over a file with no holder gives %v", err)
	}
	defer f.Close()
	b, err := os.ReadFile(filepath.Join(dir, lockName))
	if err != nil || string(b) != strconv.Itoa(os.Getpid())+"\n" {
		t.Fatalf("the lock file holds %q, %v, want the PID of the holder", b, err)
	}
}
