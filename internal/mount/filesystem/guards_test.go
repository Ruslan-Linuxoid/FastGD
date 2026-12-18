//go:build testhooks

package filesystem_test

import (
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func TestMoveIntoAFileIsNotDir(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	root := env.Emu.Root()
	env.Emu.WriteFile(root, "a.txt", []byte("a"))
	env.Emu.WriteFile(root, "b.txt", []byte("b"))
	env.Start()
	top := env.MustResolve("").Ino
	err := env.FS.Names.Rename(top, "a.txt", env.MustResolve("b.txt").Ino, "a.txt", 0)
	testenv.RequireErrno(t, err, syscall.ENOTDIR)
	if _, err := env.Resolve("a.txt"); err != nil {
		t.Fatalf("after the refused move a.txt is gone: %v", err)
	}
}
