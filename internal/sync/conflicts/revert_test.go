package conflicts

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestRevertRowPutsBackTheGroupOfDrivesName(t *testing.T) {
	t.Parallel()
	doc := stored.Item{ID: "doc", Kind: drivekinds.KindDoc, Mime: "application/vnd.google-apps.document",
		Name: "Report", Parent: "root", RName: "Report", RParent: "root"}
	s := storeWith(t, doc)
	v := s.Visible()
	if err := Rename(v, itemOf(t, s, "doc"), filetree.Key("root"), "Mine.txt", nil); err != nil {
		t.Fatal(err)
	}
	if err := revertRow(v, itemOf(t, s, "doc")); err != nil {
		t.Fatal(err)
	}
	var name, group string
	if err := s.Read().QueryRow(`SELECT name, dname FROM items WHERE id = 'doc'`).Scan(&name, &group); err != nil {
		t.Fatal(err)
	}
	if name != "Report" || group != doc.GroupName() {
		t.Fatalf("after the undoing of a rename the document is %q in the group %q, want %q in %q", name, group, "Report",
			doc.GroupName())
	}
}

func storeWith(t *testing.T, items ...stored.Item) *database.Store {
	t.Helper()
	s := rootedIn(t, t.TempDir())
	if err := s.PutItems(items); err != nil {
		t.Fatal(err)
	}
	return s
}

func rootedIn(t *testing.T, dir string) *database.Store {
	t.Helper()
	s, err := database.Open(filepath.Join(dir, "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.SetState(statekeys.RootID, "root"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTop("root", time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	return s
}

func itemOf(t *testing.T, s *database.Store, id string) stored.Item {
	t.Helper()
	it, err := s.ByID(id)
	if err != nil {
		t.Fatal(err)
	}
	return it
}
