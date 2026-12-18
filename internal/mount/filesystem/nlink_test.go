//go:build testhooks

package filesystem_test

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestARemovedOpenFileHasNoLink(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Emu.WriteFile(env.Emu.Root(), "drive.txt", []byte("of Drive"))
	env.Start()
	root := env.MustResolve("").Ino
	drive := env.MustResolve("drive.txt").Ino
	fstest.OpenFile(t, env, "drive.txt")
	made, _ := fstest.CreateFile(t, env, "", "made.txt")
	for name, ino := range map[string]uint64{"drive.txt": drive, "made.txt": made} {
		if a, err := env.FS.Nodes.GetAttr(ino); err != nil || a.Removed {
			t.Fatalf("%s before its removal: removed %v, %v", name, a.Removed, err)
		}
		if err := env.FS.Names.Unlink(root, name); err != nil {
			t.Fatal(err)
		}
		if a, err := env.FS.Nodes.GetAttr(ino); err != nil || !a.Removed {
			t.Errorf("%s removed while open: removed %v, %v", name, a.Removed, err)
		}
	}
}
