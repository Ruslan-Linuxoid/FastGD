package roothelper

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func statOf(t *testing.T, path, rel string) LocalEntry {
	t.Helper()
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatalf("no stat of %s", path)
	}
	return LocalEntry{Rel: rel, Size: st.Size, Mtime: st.Mtim.Nano(), Ctime: st.Ctim.Nano(), Ino: st.Ino}
}

func TestACopyTellsTheFileItLeft(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	rel, seen, err := s.stepSeen("a.txt", false)
	if err != nil || seen == nil {
		t.Fatalf("the copy ended with %v, telling %v", err, seen)
	}
	if want := statOf(t, filepath.Join(s.place, rel), rel); *seen != want {
		t.Fatalf("the copy tells the file it wrote as %+v, want %+v", *seen, want)
	}
	if _, seen, err = s.stepSeen("a.txt", false); err != nil || seen == nil ||
		*seen != statOf(t, filepath.Join(s.place, "a.txt"), "a.txt") {
		t.Fatalf("the copy that keeps the file of the same content tells %v, %v", seen, err)
	}
}

func TestACopyTellsTheFileItWroteNotOnePutUnderItsName(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	var written, put LocalEntry
	s.th.fault = on(stepAfterRename, func(name string) {
		path := filepath.Join(s.place, name)
		written = statOf(t, path, name)
		if os.Remove(path) != nil || os.WriteFile(path, []byte("MINE!"), 0o644) != nil {
			t.Error("the file of the copy is not swapped for one of the owner")
		}
		put = statOf(t, path, name)
	})
	_, seen, err := s.stepSeen("a.txt", true)
	if err != nil || seen == nil {
		t.Fatalf("the copy ended with %v, telling %v", err, seen)
	}
	if seen.Ino != written.Ino || seen.Ino == put.Ino {
		t.Fatalf("the copy tells inode %d, want %d, of what it wrote, not %d of the owner's", seen.Ino,
			written.Ino, put.Ino)
	}
}

func TestADeletionTakesOffOnlyTheContentItIsTold(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	s.th.fault = on(stepAfterRename, func(name string) {
		path := filepath.Join(s.place, name)
		fi, err := os.Stat(path)
		if err != nil || os.WriteFile(path, []byte("DRIVE"), 0o644) != nil ||
			os.Chtimes(path, time.Time{}, fi.ModTime()) != nil {
			t.Error("the owner does not change the file of the copy")
		}
	})
	_, seen, err := s.stepSeen("a.txt", false)
	if err != nil || seen == nil {
		t.Fatalf("the copy ended with %v, telling %v", err, seen)
	}
	s.th.fault = nil
	sum := md5.Sum([]byte("drive"))
	_, _, err = s.th.copyStep(copyRequest{Op: copyDel, Root: s.place, Rel: "a.txt", Source: s.source, Left: seen,
		MD5: hex.EncodeToString(sum[:])})
	if !errors.Is(err, ErrNotSame) {
		t.Errorf("the deletion of a file of another content ended with %v, want %v", err, ErrNotSame)
	}
	if got, err := os.ReadFile(filepath.Join(s.place, "a.txt")); err != nil || string(got) != "DRIVE" {
		t.Fatalf("the change of the owner reads %q, %v", got, err)
	}
}
