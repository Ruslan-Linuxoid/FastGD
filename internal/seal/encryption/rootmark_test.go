package encryption

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func TestTheMarkOfTheRootIsWrittenOnlyWhenItChanges(t *testing.T) {
	t.Parallel()
	p := policyOver(t, dir("root", "", false))

	err := p.store.InTx("count the writes of the mark", func(tx database.Tx) error {
		if _, err := tx.Exec(`CREATE TABLE writes(id TEXT)`); err != nil {
			return err
		}
		_, err := tx.Exec(`CREATE TRIGGER mark_written AFTER UPDATE OF sealed_folder ON items
			BEGIN INSERT INTO writes VALUES (new.id); END`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	written := func() int {
		var n int
		if err := p.store.Read().QueryRow(`SELECT count(*) FROM writes`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	p.KeepRootMark("root", &driveapi.File{SealedFolder: false})
	if n := written(); n != 0 {
		t.Errorf("the mark the root holds is written again: %d writes", n)
	}
	p.KeepRootMark("root", &driveapi.File{SealedFolder: true})
	if n := written(); n != 1 {
		t.Errorf("a new mark of the root: %d writes, want 1", n)
	}
}
