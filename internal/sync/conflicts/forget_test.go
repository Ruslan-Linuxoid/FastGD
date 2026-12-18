package conflicts

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func madeHere(t *testing.T, s *database.Store, it stored.Item) stored.Item {
	t.Helper()
	it, err := filetree.Create(s.Visible(), it)
	if err != nil {
		t.Fatal(err)
	}
	if n := opsOf(t, s, it.Ino); n != 1 {
		t.Fatalf("scenario not built: %s made here has %d operations, want its create", it.Name, n)
	}
	return it
}

func TestForgetLeavesNoOperationOfTheItem(t *testing.T) {
	t.Parallel()
	s := storeWith(t)
	file := madeHere(t, s, stored.Item{Kind: drivekinds.KindFile, Name: "a.txt", Parent: "root"})
	dir := madeHere(t, s, stored.Item{Kind: drivekinds.KindDir, Mime: "application/vnd.google-apps.folder", Name: "d",
		Parent: "root"})
	var forgot, emptied bool
	err := filetree.Change(s.Visible(), "forget", func(o filetree.Ops) (err error) {
		if forgot, err = forget(o, file.Ino); err != nil {
			return err
		}
		emptied, err = o.ForgetEmpty(dir.Ino)
		return err
	})
	if err != nil || !forgot || !emptied {
		t.Fatalf("the forget of a file and an empty folder made here gave %v, %v, %v", forgot, emptied, err)
	}
	var left int
	if err := s.Read().QueryRow(`SELECT count(*) FROM ops`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("the queue holds %d operations after the items went: %v", left, err)
	}
}
