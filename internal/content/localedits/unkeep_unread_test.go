//go:build testhooks

package localedits_test

import (
	"context"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func TestAMarkOfAFileThatCannotBeReadStays(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	fstest.EditedFromDrive(t, env, 256<<10, 8192, 396)
	id := fstest.Item(t, env, "f.bin").ID
	base := fstest.InDrive(t, env, "f.bin").HeadRevision
	olderMark(t, env, id, base)
	if err := env.FS.Store().InTx("spoil a row", func(tx database.Tx) error {
		_, err := tx.Exec(`UPDATE items SET size = 'not a number' WHERE id = ?`, id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	env.FS.UnkeepIdle(context.Background())
	for _, r := range env.Emu.Revisions(id) {
		if r.ID == base && !r.Keep {
			t.Fatal("the mark of a file whose row cannot be read was taken off")
		}
	}
	if len(env.Logs("read a file whose revision is marked Keep Forever")) == 0 {
		t.Error("the log tells nothing of the row that cannot be read")
	}
}
