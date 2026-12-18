//go:build testhooks

package conflicts_test

import (
	"sync"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func TestRemovalDuringAPollOfAnUnconfirmedCreateReachesTheTrash(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	stranded := fstest.AtStep(env, filesystem.StrandedStep)
	env.Start()
	content := testenv.RandomBytes(3000, 586)
	fstest.WriteFile(t, env, "", "f.bin", content)
	id := fstest.GiveID(t, env, "f.bin")
	env.Emu.Put(driveemulator.File{ID: id, Name: "f.bin", MimeType: "application/octet-stream",
		Parents: []string{env.Emu.Root()}, Content: content})
	if err := env.FS.Store().InTx("try the create", func(tx database.Tx) error {
		_, err := tx.Exec(`UPDATE items SET create_tried = 1 WHERE id = ?`, id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	stranded(func() { once.Do(func() { fstest.Unlink(t, env, "", "f.bin") }) })
	fstest.Poll(t, env)
	fstest.RequireNoLost(t, env)
	fstest.UploadAll(t, env)
	if f, ok := env.Emu.Get(id); !ok || !f.Trashed {
		t.Fatalf("the file removed here is in Drive %v, in its trash %v", ok, f.Trashed)
	}
}
