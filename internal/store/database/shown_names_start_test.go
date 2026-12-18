package database

import (
	"maps"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestHiddenShortcutGivesUpItsName(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	link := shortcut("link", "root", "x", "target")
	mustPut(t, s, dir("far", "root", "far"), file("target", "far", "t"), link)
	wantShown(t, s, "root", map[string]string{"far": "far", "x": "link"})

	gone := file("target", "far", "t")
	gone.Trashed = true
	apply(t, s, stored.Change{ID: "target", Item: gone})
	wantShown(t, s, "root", map[string]string{"far": "far"})
	apply(t, s, stored.Change{ID: "f", Item: file("f", "root", "x")})
	wantShown(t, s, "root", map[string]string{"far": "far", "x": "f"})

	apply(t, s, stored.Change{ID: "target", Item: file("target", "far", "t")})
	wantShown(t, s, "root", map[string]string{"far": "far", "x": "f", "x (1)": "link"})
}

func TestLostAndFoundTakesItsNameAtAStart(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "meta.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	setRoot(t, s)
	theirs := dir("theirs", "root", drivekinds.LostName)
	theirs.Ctime = time.Unix(1, 0)
	mustPut(t, s, theirs)
	wantShown(t, s, "root", map[string]string{drivekinds.LostName: "theirs"})
	got := addLostAndRequireNames(t, s)

	if _, err := s.w.Exec(`UPDATE items SET shown_as = '' WHERE id NOT IN (?, ?, ?, ?)`, drivekinds.TopID, "root",
		drivekinds.SharedWithMeID,
		drivekinds.SharedDrivesID); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	if again := shownIn(t, s, drivekinds.TopID); !maps.Equal(again, got) {
		t.Fatalf("after the names were given anew the root shows %v, want %v", again, got)
	}
	wantShown(t, s, "root", map[string]string{drivekinds.LostName: "theirs"})
}

func TestNulInADriveNameShowsAsItsStandIn(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	setRoot(t, s)
	mustPut(t, s, at(1, "odd", "a\x00b/c.txt"))
	wantShown(t, s, "root", map[string]string{"a␀b／c.txt": "odd"})
}

func addLostAndRequireNames(t *testing.T, s *Store) map[string]string {
	t.Helper()

	err := s.InTx("add to Lost and Found", func(tx Tx) error {
		_, err := tx.Exec(`INSERT INTO items(id, kind, mime, name, parent, dname, trashed, size, md5, version, mtime, ctime,
			r_exists, dirty, lost) VALUES
			('lost', ?, ?, ?, ?, ?, 0, 0, '', 0, 50, 50, 0, 0, 1),
			('copy', ?, 'text/plain', 'a.txt', 'lost', ?, 0, 1, '', 0, 50, 50, 0, 1, 1)`,
			drivekinds.KindDir, drivekinds.MimeFolder, drivekinds.LostName, drivekinds.TopID,
			stored.Item{Name: drivekinds.LostName, Mime: drivekinds.MimeFolder}.GroupName(),
			drivekinds.KindFile, stored.Item{Name: "a.txt", Mime: "text/plain"}.GroupName())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	got := shownIn(t, s, drivekinds.TopID)
	if got[drivekinds.LostName] == "" || got[drivekinds.LostName] == "theirs" || got[drivekinds.MyDriveName] != "root" {
		t.Fatalf("the root of the mount shows %v, want Lost and Found under its name beside My Drive", got)
	}
	return got
}
