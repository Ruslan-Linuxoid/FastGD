package conflicts

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestAFolderTurnedDownGoesWithItsServiceFileBesideSharedWithMe(t *testing.T) {
	s := settle(t, t.TempDir(), newDrive(), nil)
	project := stored.Item{ID: "p", Kind: drivekinds.KindDir, Mime: drivekinds.MimeFolder, Name: "Project",
		Parent: drivekinds.SharedWithMeID, Shared: true}
	namesake := stored.Item{ID: "n", Kind: drivekinds.KindFile, Mime: "text/plain", Name: "Made", Parent: "p",
		Shared: true}
	if err := s.store.PutItems([]stored.Item{project, namesake}); err != nil {
		t.Fatal(err)
	}
	dir, err := filetree.Create(s.store.Visible(), stored.Item{Kind: drivekinds.KindDir,
		Mime: drivekinds.MimeFolder, Name: "Made", Parent: "root", Mtime: time.Now(), Ctime: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	lock, err := filetree.Create(s.store.Visible(), stored.Item{Kind: drivekinds.KindFile, Name: ".~lock.a.odt#",
		Parent: dir.ID, Service: true, Mtime: time.Now(), Ctime: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Undo.Revert(context.Background(), dir.Ino, []stored.Ino{lock.Ino}, 1, errBadRequest); err != nil {
		t.Fatal(err)
	}
	requireGoneBesideShared(t, s.store, []stored.Item{dir, lock}, []stored.Item{project, namesake})
}

func requireGoneBesideShared(t *testing.T, s *database.Store, gone, kept []stored.Item) {
	t.Helper()
	for _, it := range gone {
		if now, err := s.ByIno(it.Ino); !errors.Is(err, database.ErrNotFound) && !now.Trashed {
			t.Fatalf("%s is left after its folder was turned down: %+v, %v", it.Name, now, err)
		}
	}
	for _, it := range kept {
		if now, err := s.ByID(it.ID); err != nil || now.Trashed || now.Parent != it.Parent {
			t.Fatalf("%s of Shared with me changed with the folder turned down: %+v, %v", it.Name, now, err)
		}
	}
}
