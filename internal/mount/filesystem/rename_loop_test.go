//go:build testhooks

package filesystem_test

import (
	"path/filepath"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestAMoveIntoFoldersInsideOneAnotherIsRefused(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	root := env.Emu.Root()
	env.Emu.Mkdir(root, "a")
	x := env.Emu.Mkdir(root, "x")
	y := env.Emu.Mkdir(x, "y")
	env.Start()
	into := env.MustResolve("x/y").Ino
	if err := env.FS.Close(); err != nil {
		t.Fatal(err)
	}
	env.FS = nil
	if err := fstest.ExecSQL(filepath.Join(env.Dir, "meta.db"),
		`UPDATE items SET parent = '`+y+`' WHERE id = '`+x+`'`); err != nil {
		t.Fatal(err)
	}
	env.Emu.SetOffline(true)
	env.Start()
	err := env.FS.Names.Rename(env.MustResolve("").Ino, "a", into, "a", 0)
	testenv.RequireErrno(t, err, syscall.ELOOP)
	if got := env.MustResolve("a"); got.Ino == 0 {
		t.Fatal("the folder refused its move is gone from the root")
	}
}
