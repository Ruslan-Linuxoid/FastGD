package linkedfolders_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/linkedfolders"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
)

type markingFS struct {
	*filesystem.FS

	marked map[string]bool
}

func (f *markingFS) SealFolder(id string) error { f.marked[id] = true; return nil }

func (f *markingFS) SwitchSeal(id string, on bool) error { f.marked[id] = on; return nil }

func (f *markingFS) SealedBy(id string) string {
	if f.marked[id] {
		return id
	}
	return ""
}

func TestAFailedAddToSealLeavesTheMarksAsTheyWere(t *testing.T) {
	t.Parallel()
	for _, mode := range []folderlist.Mode{folderlist.Stream, folderlist.Backup} {
		for _, had := range []bool{false, true} {
			s := newStand(t)
			fs := &markingFS{FS: s.env.FS, marked: map[string]bool{s.docs: had}}
			m := linkedfolders.New(linkedfolders.Options{Dir: s.dir, MountPoint: s.mnt, Root: true, Helper: &fakeBinder{},
				Mounts: standMounts{s}, Log: slog.New(slog.DiscardHandler)})
			if err := m.Start(t.Context(), fs); err != nil {
				t.Fatal(err)
			}

			if err := os.MkdirAll(filepath.Join(s.dir, folderlist.ListFile, "x"), 0o700); err != nil {
				t.Fatal(err)
			}
			if _, err := m.Add(t.Context(), "My Drive/Work/Docs", s.place("docs"), mode, true); err == nil {
				t.Fatalf("%s: an add whose list cannot be written went", mode)
			}
			if fs.marked[s.docs] != had {
				t.Errorf("%s: the folder is marked to seal %v after a failed add, %v before", mode, fs.marked[s.docs], had)
			}
		}
	}
}
