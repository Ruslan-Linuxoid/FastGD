package roothelper

import (
	"crypto/md5"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func (s copyStand) backupStep(t *testing.T, req copyRequest) (reply, error) {
	t.Helper()
	req.Root, req.Source = s.place, filepath.Join(s.th.mountPoint, "Work", "Docs")
	if req.Rel == "" {
		req.Rel = "."
	}
	return s.th.backupStep(req)
}

func TestABackupListsItsPlace(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	s.put(t, map[string]string{"a.txt": "mine", "sub/b.txt": "b"})
	if err := os.Symlink("/etc/passwd", filepath.Join(s.place, "link")); err != nil {
		t.Fatal(err)
	}
	rep, err := s.backupStep(t, copyRequest{Op: backupList})
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(rep.Entries))
	for _, e := range rep.Entries {
		got = append(got, e.Rel)
		if e.Rel == "link" && !e.Link {
			t.Error("the link is listed as no link")
		}
	}
	slices.Sort(got)
	if want := []string{"a.txt", "link", "sub", "sub/b.txt"}; !slices.Equal(got, want) {
		t.Fatalf("the place lists %q, want %q", got, want)
	}
}

func TestABackupPutsTheFilesOfItsPlace(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	s.put(t, map[string]string{"a.txt": "mine", "sub/b.txt": "b"})
	if err := os.Symlink("/etc/passwd", filepath.Join(s.place, "link")); err != nil {
		t.Fatal(err)
	}
	rep, err := s.backupStep(t, copyRequest{Op: backupPut, Rel: "a.txt", Dest: "a.txt"})
	if err != nil || rep.Path != "a (1).txt" {
		t.Fatalf("a new file over the file of the mount went to %q, %v", rep.Path, err)
	}
	sum := md5.Sum([]byte("mine"))
	if rep.MD5 != hex.EncodeToString(sum[:]) {
		t.Errorf("the put tells the md5 %q of what it read, want that of the file", rep.MD5)
	}
	for _, req := range []copyRequest{{Op: backupPut, Rel: "sub/b.txt", Dest: "new/b.txt"},
		{Op: backupPut, Rel: "a.txt", Dest: "a.txt", Replace: true}} {
		if _, err := s.backupStep(t, req); err != nil {
			t.Fatal(err)
		}
	}
	docs := filepath.Join(s.th.mountPoint, "Work", "Docs")
	requireHolds(t, docs, map[string]string{"a.txt": "mine", "a (1).txt": "mine", "new/b.txt": "b"})
	for _, req := range []copyRequest{{Op: backupPut, Rel: "link", Dest: "link"},
		{Op: backupPut, Rel: "../outside", Dest: "x"}} {
		if _, err := s.backupStep(t, req); err == nil {
			t.Errorf("%s was put in the mount", req.Rel)
		}
	}
}
