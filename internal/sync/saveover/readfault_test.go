//go:build testhooks

package saveover_test

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestSaveOverThatCannotReadTheFileAfterwardsTellsSo(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
	env.Start()
	fstest.WriteFile(t, env, "", "doc.tmp", []byte("new"))
	ino := stored.Ino(env.MustResolve("doc.tmp").Ino)

	database.FailItemReads(env.FS.Store(), func(it stored.Item) error {
		if it.Ino == ino && it.ID == id {
			return fstest.ErrDiskRead
		}
		return nil
	})
	fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
	database.FailItemReads(env.FS.Store(), nil)
	if len(env.Logs("read the file that took the fileId of the one it was saved over")) == 0 {
		t.Fatal("the log does not tell of the read that failed")
	}
}
