package lostfound_test

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

func TestAConflictedNameKeepsTheExtension(t *testing.T) {
	t.Setenv("TZ", "UTC")
	at := time.Date(2026, 11, 20, 14, 5, 59, 0, time.UTC)
	for name, want := range map[string]string{
		"a.odt":      "a (conflict 2026-11-20 14-05-59).odt",
		"a.tar.gz":   "a.tar (conflict 2026-11-20 14-05-59).gz",
		"notes":      "notes (conflict 2026-11-20 14-05-59)",
		".bashrc":    ".bashrc (conflict 2026-11-20 14-05-59)",
		"a b (1).md": "a b (1) (conflict 2026-11-20 14-05-59).md",
	} {
		if got := lostfound.Conflicted(name, at); got != want {
			t.Errorf("%q in conflict is %q, want %q", name, got, want)
		}
	}
}

func TestPathDirsAreTheFoldersAboveTheName(t *testing.T) {
	t.Parallel()
	for was, want := range map[string][]string{
		"a.txt":                  nil,
		"Reports/a.txt":          {"Reports"},
		"Reports/2026/Q4/a.txt":  {"Reports", "2026", "Q4"},
		"My Drive/Reports/a.txt": {"My Drive", "Reports"},
	} {
		if got := lostfound.PathDirs(was); !slices.Equal(got, want) {
			t.Errorf("the folders of %q are %q, want %q", was, got, want)
		}
	}
}

func store(tb testing.TB) *database.Store {
	tb.Helper()
	s, err := database.Open(filepath.Join(tb.TempDir(), "meta.db"))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { s.Close() })
	if err := s.SetState(statekeys.RootID, "root"); err != nil {
		tb.Fatal(err)
	}
	if err := s.SetTop("root", time.Unix(0, 0)); err != nil {
		tb.Fatal(err)
	}
	return s
}

func TestMoveInPutsTheFileUnderTheFoldersOfItsPath(t *testing.T) {
	t.Parallel()
	s := store(t)
	it, err := filetree.Create(s.Visible(), stored.Item{Kind: drivekinds.KindFile, Name: "a.txt", Parent: "root"})
	if err != nil {
		t.Fatal(err)
	}
	sh, err := lostfound.MoveIn(s.Visible(), it, "", []string{"docs"}, "a (conflict).txt", nil, nil, time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(sh.Dirs) != 2 || sh.Dirs[0].Name != drivekinds.LostName || sh.Dirs[0].Parent != drivekinds.TopID ||
		sh.Dirs[1].Name != "docs" || sh.Dirs[1].Parent != sh.Dirs[0].ID {
		t.Fatalf("the folders made are %+v", sh.Dirs)
	}
	requireLost(t, s, it.Ino, "a (conflict).txt", sh.Dirs[1].ID)
	requireLost(t, s, sh.Dirs[0].Ino, drivekinds.LostName, drivekinds.TopID)
	requireLost(t, s, sh.Dirs[1].Ino, "docs", sh.Dirs[0].ID)
}

func requireLost(t *testing.T, s *database.Store, ino stored.Ino, name, parent string) {
	t.Helper()
	got, err := s.ByIno(ino)
	if err != nil || !got.Lost || got.Name != name || got.Parent != parent {
		t.Fatalf("%s is %+v, %v; want it of Lost and Found under %s", name, got, err, parent)
	}
}

func TestLostAndFoundKeepsToItself(t *testing.T) {
	t.Parallel()
	root := stored.Item{ID: "root"}
	top := stored.Item{ID: "lf", Lost: true}
	dir := stored.Item{ID: "docs", Lost: true}
	lost := stored.Item{ID: "a", Lost: true}
	mine := stored.Item{ID: "b"}
	for what, c := range map[string]struct {
		err  error
		want bool
	}{
		"a move into Lost and Found":      {lostfound.MayMove(mine, root, dir), true},
		"a move of Lost and Found itself": {lostfound.MayMove(top, root, root), true},
		"a create in Lost and Found":      {lostfound.MayCreateIn(dir), true},
		"a rename inside Lost and Found":  {lostfound.MayMove(lost, dir, dir), false},
		"a move out of Lost and Found":    {lostfound.MayMove(lost, dir, root), false},
		"a create in My Drive":            {lostfound.MayCreateIn(root), false},
		"a move outside Lost and Found":   {lostfound.MayMove(mine, root, root), false},
	} {
		if refused := errors.Is(c.err, lostfound.ErrLostOnly); refused != c.want {
			t.Errorf("%s: refused %v, want %v (%v)", what, refused, c.want, c.err)
		}
	}
}
