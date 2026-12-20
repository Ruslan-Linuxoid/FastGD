package database

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func openTest(tb testing.TB) *Store {
	tb.Helper()
	s, err := Open(filepath.Join(tb.TempDir(), "meta.db"))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { s.Close() })
	return s
}

func mustPut(tb testing.TB, s *Store, items ...stored.Item) {
	tb.Helper()
	if err := s.PutItems(items); err != nil {
		tb.Fatal(err)
	}
}

func setRoot(tb testing.TB, s *Store) {
	tb.Helper()
	if err := s.SetState(statekeys.RootID, "root"); err != nil {
		tb.Fatal(err)
	}
	if err := s.SetTop("root", time.Unix(0, 0)); err != nil {
		tb.Fatal(err)
	}
}

func dir(id, parent, name string) stored.Item {
	return stored.Item{ID: id, Kind: drivekinds.KindDir, Mime: drivekinds.MimeFolder, Name: name, Parent: parent}
}

func file(id, parent, name string) stored.Item {
	return stored.Item{ID: id, Kind: drivekinds.KindFile, Mime: "text/plain", Name: name, Parent: parent}
}

func TestByIDPathAndChildren(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)

	mustPut(t, s, file("f1", "d2", "deep.txt"))
	mustPut(t, s, dir("d1", "root", "a"), dir("d2", "d1", "b"))

	it, err := s.ByID("f1")
	if err != nil || it.Name != "deep.txt" || it.Parent != "d2" {
		t.Fatalf("ByID = %+v, %v", it, err)
	}
	requirePathsOfTheDeepFile(t, s)
	requireTheDeepFileIsTheOnlyChild(t, s)
	root, err := s.ByIno(stored.RootIno)
	if err != nil || root.ID != drivekinds.TopID {
		t.Fatalf("ByIno(root) = %+v, %v", root, err)
	}
	if _, err := s.ByID("nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ByID(nope) err %v", err)
	}
}

func requirePathsOfTheDeepFile(t *testing.T, s *Store) {
	t.Helper()
	if p, err := s.Path("f1"); err != nil || p != "My Drive/a/b/deep.txt" {
		t.Fatalf("Path = %q, %v", p, err)
	}
	if p, err := s.Path("root"); err != nil || p != drivekinds.MyDriveName {
		t.Fatalf("Path(root) = %q, %v", p, err)
	}
}

func requireTheDeepFileIsTheOnlyChild(t *testing.T, s *Store) {
	t.Helper()
	kids, err := s.Children("d2")
	if err != nil || len(kids) != 1 || kids[0].ID != "f1" || kids[0].Display != "deep.txt" {
		t.Fatalf("Children = %+v, %v", kids, err)
	}
}

func TestInoSurvivesUpdate(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	mustPut(t, s, file("f", "root", "x"))
	before, _ := s.ByID("f")
	mustPut(t, s, file("g", "root", "y"))
	renamed := file("f", "root", "z")
	mustPut(t, s, renamed)
	after, _ := s.ByID("f")
	if before.Ino != after.Ino || after.Name != "z" {
		t.Fatalf("before %+v after %+v", before, after)
	}
}

func TestPathOfHiddenItems(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	trashedDir := dir("td", "root", "trash")
	trashedDir.Trashed = true
	mustPut(t, s, trashedDir, file("in", "td", "f"), file("orphan", "", "o"), file("foreign", "elsewhere", "x"))

	hides := map[string]string{
		"td":      `"trash" (td) is in the trash`,
		"in":      `"trash" (td) is in the trash`,
		"orphan":  `"o" (orphan) lies in no folder`,
		"foreign": `"x" (foreign) lies in folder elsewhere, which has no row`,
	}
	for id, why := range hides {
		if p, err := s.Path(id); !errors.Is(err, ErrNotShown) || !strings.HasSuffix(err.Error(), why) {
			t.Errorf("Path(%s) = %q, %v; want ErrNotShown ending %q", id, p, err, why)
		}
	}
}

func TestPathNeedsNoEscaping(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "a?b#c%d e")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	s, err := Open(filepath.Join(dir, "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SetState(statekeys.Undone, "v"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "meta.db")); err != nil {
		t.Fatal(err)
	}
}

func TestSchemaVersionMismatchRefused(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "meta.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.w.Exec(`PRAGMA user_version = 999`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := Open(path); err == nil {
		t.Fatal("opened a database with a foreign schema version")
	}
}

func BenchmarkChildren(b *testing.B) {
	s := openTest(b)
	setRoot(b, s)
	const folders, perFolder = 2000, 100
	batch := make([]stored.Item, 0, perFolder+1)
	for d := range folders {
		did := fmt.Sprintf("d%05d", d)
		batch = append(batch[:0], dir(did, "root", did))
		for f := range perFolder {
			it := file(fmt.Sprintf("f%05d_%03d", d, f), did, fmt.Sprintf("file %03d.jpg", f))
			it.Size = int64(f)
			batch = append(batch, it)
		}
		mustPut(b, s, batch...)
	}
	n := 0
	for b.Loop() {
		kids, err := s.Children(fmt.Sprintf("d%05d", n%folders))
		if err != nil || len(kids) != perFolder {
			b.Fatalf("Children: %d, %v", len(kids), err)
		}
		n++
	}
	if per := b.Elapsed() / time.Duration(n); per >= time.Millisecond {
		b.Fatalf("listing 100 of 200000 items takes %v, want under 1ms", per)
	}
}
