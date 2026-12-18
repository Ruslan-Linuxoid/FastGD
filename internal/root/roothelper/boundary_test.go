package roothelper

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

type approvedAs []folderlist.Mode

func (a approvedAs) Allows(target string, modes ...folderlist.Mode) error {
	for _, m := range modes {
		if slices.Contains(a, m) {
			return nil
		}
	}
	return fmt.Errorf("%s: %w", target, folderlist.ErrNotApproved)
}

func TestEveryRefusalOfTheBoundaryCarriesItsCode(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		set  func(t *testing.T, s *copyStand)
		rel  string
		code string
	}{
		"a place off the list": {func(_ *testing.T, s *copyStand) { s.th.places = nil }, "a.txt", CodeNotApproved},
		"a mode that takes no write": {func(_ *testing.T,
			s *copyStand) {
			s.th.places = approvedAs{folderlist.Backup}
		}, "a.txt", CodeNotApproved},
		"a place of a stream alone": {func(_ *testing.T,
			s *copyStand) {
			s.th.places = approvedAs{folderlist.Stream}
		}, "a.txt", CodeNotApproved},
		"a path that climbs out":        {nil, "../a.txt", CodeOutsidePlace},
		"a path that climbs out inside": {nil, "sub/../../a.txt", CodeOutsidePlace},
		"an absolute path":              {nil, "/etc/a.txt", CodeOutsidePlace},
		"a link on the way":             {linkBelow("link"), "link/a.txt", CodeOutsidePlace},
		"a link deeper on the way":      {linkBelow("deep/link"), "deep/link/in/a.txt", CodeOutsidePlace},
		"a place that is a link":        {placeIsLink, "a.txt", CodePlaceTaken},
		"a place of another user": {func(_ *testing.T, s *copyStand) { s.th.owner = os.Getuid() + 1 }, "a.txt",
			CodePlaceTaken},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newCopyStand(t)
			if err := os.MkdirAll(s.place, 0o755); err != nil {
				t.Fatal(err)
			}
			if c.set != nil {
				c.set(t, &s)
			}
			_, err := s.step(c.rel, true)
			if got := codeOf(err); err == nil || got != c.code {
				t.Errorf("the step gave %v with the code %q, want the code %q", err, got, c.code)
			}
			requireNothingWritten(t, s.th.outside, "a.txt")
		})
	}
}

func linkBelow(rel string) func(t *testing.T, s *copyStand) {
	return func(t *testing.T, s *copyStand) {
		t.Helper()
		away := filepath.Join(s.th.outside, "away")
		if err := os.MkdirAll(filepath.Join(away, "in"), 0o755); err != nil {
			t.Fatal(err)
		}
		at := filepath.Join(s.place, rel)
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(away, at); err != nil {
			t.Fatal(err)
		}
	}
}

func placeIsLink(t *testing.T, s *copyStand) {
	t.Helper()
	held := filepath.Join(s.th.outside, "held")
	if err := os.Mkdir(held, 0o755); err != nil {
		t.Fatal(err)
	}
	s.place = filepath.Join(s.th.outside, "linked")
	if err := os.Symlink(held, s.place); err != nil {
		t.Fatal(err)
	}
}

func requireNothingWritten(t *testing.T, dir, name string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, _ os.DirEntry, err error) error {
		if err == nil && filepath.Base(p) == name {
			return errors.New(p)
		}
		return nil
	})
	if err != nil {
		t.Errorf("a refused step wrote %v", err)
	}
}

func TestAnUnknownStepTouchesNoPlace(t *testing.T) {
	t.Parallel()
	for op, mode := range map[string]folderlist.Mode{opBind: folderlist.Stream, opWatch: folderlist.Backup,
		copyCheck: folderlist.Download} {
		s := newCopyStand(t)
		s.th.places = approvedAs{mode}
		_, _, err := s.th.copyStep(copyRequest{Op: op, Root: s.place, Rel: "a.txt", Source: s.source})
		if err == nil {
			t.Errorf("a step of a copy named %q went through", op)
		}
		if _, err := os.Lstat(s.place); !os.IsNotExist(err) {
			t.Errorf("the place of a step named %q was made: %v", op, err)
		}
	}
}

func TestAStepFollowsNoLinkInsideItsPlace(t *testing.T) {
	t.Parallel()
	for _, op := range []string{copyDel, copyMode, copyFile} {
		s := newCopyStand(t)
		s.put(t, map[string]string{"real/a.txt": "owner's"})
		if err := os.Symlink("real", filepath.Join(s.place, "alias")); err != nil {
			t.Fatal(err)
		}
		_, _, err := s.th.copyStep(copyRequest{Op: op, Root: s.place, Rel: "alias/a.txt", Source: s.source, Replace: true,
			ReadOnly: true})
		if got := codeOf(err); got != CodeOutsidePlace {
			t.Errorf("the step %s through a link of the place gave %v with the code %q", op, err, got)
		}
		kept := filepath.Join(s.place, "real", "a.txt")
		data, rerr := os.ReadFile(kept)
		fi, serr := os.Stat(kept)
		if rerr != nil || serr != nil || string(data) != "owner's" || fi.Mode().Perm()&0o200 == 0 {
			t.Errorf("after the step %s the file behind the link is %q, %v: %v, %v", op, data, fi, rerr, serr)
		}
	}
}

func listed(t *testing.T, s copyStand) LocalEntry {
	t.Helper()
	rep, err := s.th.backupStep(copyRequest{Op: backupList, Root: s.place, Rel: ".", Source: s.source})
	if err != nil || len(rep.Entries) != 1 {
		t.Fatalf("the place lists %+v: %v", rep.Entries, err)
	}
	return rep.Entries[0]
}

func del(s copyStand, was LocalEntry) error {
	_, _, err := s.th.copyStep(copyRequest{Op: copyDel, Root: s.place, Rel: "a.txt", Source: s.source, Left: &was})
	return err
}

func TestADeletionTakesOnlyTheFileTheCopyLeft(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(e *LocalEntry){
		"another size":  func(e *LocalEntry) { e.Size++ },
		"another time":  func(e *LocalEntry) { e.Mtime++ },
		"another ctime": func(e *LocalEntry) { e.Ctime++ },
		"another inode": func(e *LocalEntry) { e.Ino++ },
	} {
		s := newCopyStand(t)
		s.put(t, map[string]string{"a.txt": "owner's"})
		was := listed(t, s)
		change(&was)
		if err := del(s, was); codeOf(err) != CodeNotSame {
			t.Errorf("a deletion of a file of %s gave %v", name, err)
		}
		if data, err := os.ReadFile(filepath.Join(s.place, "a.txt")); err != nil || string(data) != "owner's" {
			t.Errorf("after a refused deletion of a file of %s the place holds %q: %v", name, data, err)
		}
	}
	s := newCopyStand(t)
	s.put(t, map[string]string{"a.txt": "copy"})
	if err := del(s, listed(t, s)); err != nil {
		t.Fatalf("the file the copy left is not deleted: %v", err)
	}
	if names, err := os.ReadDir(s.place); err != nil || len(names) != 0 {
		t.Fatalf("after the deletion the place holds %v: %v", names, err)
	}
}

func TestAFileSwappedInTheWindowOfADeletionStays(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	s.put(t, map[string]string{"a.txt": "copy"})
	was := listed(t, s)
	s.th.fault = on(stepBeforeGone, func(name string) {
		mine := filepath.Join(s.th.outside, "mine")
		if os.WriteFile(mine, []byte("MINE"), 0o600) != nil || os.Rename(mine, filepath.Join(s.place, name)) != nil {
			t.Error("the file of the owner is not put under the name")
		}
	})
	if err := del(s, was); codeOf(err) != CodeNotSame {
		t.Errorf("a deletion of a file swapped in the window gave %v", err)
	}
	names, _ := os.ReadDir(s.place)
	if data, err := os.ReadFile(filepath.Join(s.place, "a.txt")); err != nil || string(data) != "MINE" || len(names) != 1 {
		t.Errorf("after the swap the place holds %v, a.txt of %q: %v", names, data, err)
	}
}
