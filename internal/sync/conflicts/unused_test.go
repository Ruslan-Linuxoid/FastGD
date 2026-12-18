package conflicts

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestABusyItemOrOneOfDriveIsNotForgotten(t *testing.T) {
	t.Parallel()
	s := storeWith(t, stored.Item{ID: "file", Parent: "root", Name: "a.txt", Kind: drivekinds.KindFile, RExists: true})
	mine, err := filetree.Create(s.Visible(), stored.Item{Kind: drivekinds.KindFile, Name: "b.txt", Parent: "root"})
	if err != nil {
		t.Fatal(err)
	}
	if err := filetree.Trash(s.Visible(), mine.Ino); err != nil {
		t.Fatal(err)
	}
	for what, c := range map[string]struct {
		ino  stored.Ino
		busy bool
		want bool
	}{
		"a busy item":                          {mine.Ino, true, false},
		"an item of Drive":                     {itemOf(t, s, "file").Ino, false, false},
		"an item the database does not hold":   {stored.Ino(99999), false, false},
		"an item trashed here, never in Drive": {mine.Ino, false, true},
	} {
		if _, ok := forgettable(s, c.ino, c.busy); ok != c.want {
			t.Errorf("%s may be forgotten %v, want %v", what, ok, c.want)
		}
	}
}
