//go:build testhooks

package filesystem_test

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestRmdirRemovesAFolderWhileItsParentGetsAFileID(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	fstest.Mkdir(t, env, "", "work")
	fstest.Mkdir(t, env, "work", "n1")
	work := env.MustResolve("work").Ino
	given := false
	database.FailItemReads(env.FS.Store(), func(it stored.Item) error {
		if it.Ino != stored.Ino(work) || given {
			return nil
		}
		given = true
		if _, err := env.FS.GiveID(work); err != nil {
			t.Errorf("give a fileId to the folder: %v", err)
		}
		return nil
	})
	err := env.FS.Names.Rmdir(work, "n1")
	database.FailItemReads(env.FS.Store(), nil)
	if !given {
		t.Fatal("scenario not built: rmdir did not read the folder it removes from")
	}
	if err != nil {
		t.Fatalf("rmdir of the empty folder: %v", err)
	}
}
