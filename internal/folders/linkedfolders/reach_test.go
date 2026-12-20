package linkedfolders_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/linkedfolders"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
)

func TestTheFoldersAreBoundWhenTheMountIsOutOfReach(t *testing.T) {
	t.Parallel()
	s := newStand(t)
	home := filepath.Join(t.TempDir(), "home")
	s.mnt = filepath.Join(home, "fastgd", "you")
	if err := os.MkdirAll(s.mnt, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(home, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(home, 0o700) })
	b := &fakeBinder{}
	m := s.manager(t, true, b)
	got, err := m.Add(t.Context(), "My Drive/Work/Docs", s.place("docs"), folderlist.Stream, false)
	if err != nil || got != linkedfolders.AddedBound || len(b.bound) != 1 {
		t.Fatalf("add: %q, %v; the helper was asked %q", got, err, b.bound)
	}
}

func TestABoundFolderIsNotBoundAgain(t *testing.T) {
	t.Parallel()
	docs := mounttable.Mount{Dev: standDev, Root: "/My Drive/Work/Docs", Type: mounttable.MountType}
	work, other := docs, docs
	work.Root, other.Dev = "/My Drive/Work", standDev+1
	for name, c := range map[string]struct {
		shows mounttable.Mount
		binds int
	}{"its own": {docs, 1}, "another folder": {work, 2}, "another mount": {other, 2}} {
		s := newStand(t)
		b := &fakeBinder{}
		m := s.manager(t, true, b)
		if _, err := m.Add(t.Context(), "My Drive/Work/Docs", s.place("docs"), folderlist.Stream, false); err != nil {
			t.Fatal(err)
		}
		s.shows = map[string]mounttable.Mount{s.place("docs"): c.shows}
		m.Tick(t.Context())
		if len(b.bound) != c.binds {
			t.Errorf("a binding of %s: the helper was asked to bind %q; want %d binds", name, b.bound, c.binds)
		}
	}
}

func TestARenamedFolderIsNotBoundAgain(t *testing.T) {
	t.Parallel()
	for name, root := range map[string]string{
		"old path": "/My Drive/Work/Docs", "path marked deleted": "/My Drive/Work/Docs//deleted",
	} {
		s := newStand(t)
		b := &fakeBinder{}
		m := s.manager(t, true, b)
		if _, err := m.Add(t.Context(), "My Drive/Work/Docs", s.place("docs"), folderlist.Stream, false); err != nil {
			t.Fatal(err)
		}
		s.env.Emu.Update(s.docs, func(f *driveemulator.File) { f.Name = "Papers" })
		poll(t, s.env)
		s.shows = map[string]mounttable.Mount{s.place("docs"): {Dev: standDev, Root: root, Type: mounttable.MountType}}
		m.Tick(t.Context())
		if len(b.bound) != 1 {
			t.Errorf("a binding shown at its %s: the helper was asked to bind %q; want 1 bind", name, b.bound)
		}
	}
}

func TestAPlaceInsideTheMountThroughALinkIsRefused(t *testing.T) {
	t.Parallel()
	for name, viaLink := range map[string]bool{"config through the link": true, "place through the link": false} {
		s := newStand(t)
		dir, link := t.TempDir(), filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(dir, link); err != nil {
			t.Fatal(err)
		}
		mnt, other := filepath.Join(dir, "mnt"), filepath.Join(link, "mnt")
		if viaLink {
			mnt, other = other, mnt
		}
		if err := os.Mkdir(filepath.Join(dir, "mnt"), 0o755); err != nil {
			t.Fatal(err)
		}
		s.mnt = mnt
		m := s.manager(t, true, &fakeBinder{})
		for _, mode := range []folderlist.Mode{folderlist.Stream, folderlist.Download} {
			_, err := m.Add(t.Context(), "My Drive/Work/Docs", filepath.Join(other, "in"), mode, false)
			if !errors.Is(err, folderlist.ErrPlaceTaken) {
				t.Errorf("%s: a %q place inside the mount: %v; want it taken", name, mode, err)
			}
		}
	}
}
