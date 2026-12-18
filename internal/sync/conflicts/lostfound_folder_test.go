//go:build testhooks

package conflicts_test

import (
	"slices"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestLocalVersionGoesToLostAndFoundWithoutFileIDs(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id, local := fstest.Report(t, env)
	theirs := testenv.RandomBytes(10000, 405)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = theirs })
	fstest.Poll(t, env)

	fstest.RequireShelved(t, env, "Reports/2026", "a", ".odt", local)
	env.Restart()
	fstest.EmptyIDPool(t, env)

	fh := fstest.OpenWriter(t, env, "Reports/2026/a.odt", 0)
	fstest.Write(t, env, fh, 0, []byte("mine again"))
	env.FS.Files.Release(fh)
	mine := append([]byte(nil), theirs...)
	copy(mine, "mine again")
	fh = fstest.OpenWriter(t, env, "Reports/2026/a.odt", 0)
	fstest.MustRead(t, env, fh, 0, len(mine))
	env.FS.Files.Release(fh)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = []byte("theirs again") })
	fstest.Poll(t, env)
	names := fstest.LostNames(env, fstest.LostDir+"/Reports/2026")
	if len(names) != 2 {
		t.Fatalf("Lost and Found holds %q, want the two local versions", names)
	}
	keyed := 0
	for _, n := range names {
		if drivekinds.IsLocalKey(fstest.Item(t, env, fstest.LostDir+"/Reports/2026/"+n).ID) {
			keyed++
		}
	}
	if keyed != len(names) {
		t.Fatalf("%d of the %d local versions live under a key of their own, want every one", keyed, len(names))
	}
	if got := fstest.ReadAll(t, env, "Reports/2026/a.odt"); string(got) != "theirs again" {
		t.Fatalf("the file reads %q under its own name", got)
	}
}

func TestLostAndFoundKeepsItsNameFromAFolderOfDrive(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	theirs := env.Emu.Mkdir(env.Emu.Root(), drivekinds.LostName)
	env.Emu.WriteFile(theirs, "inside.txt", []byte("of Drive"))
	id, _ := fstest.Report(t, env)
	check := func(when string) {
		t.Helper()
		if it := fstest.Item(t, env, drivekinds.LostName); it.ID != theirs {
			t.Fatalf("%s the name in My Drive shows %q, want the folder of Drive", when, it.ID)
		}
		if got := env.Names(drivekinds.LostName); !slices.Equal(got, []string{"inside.txt"}) {
			t.Fatalf("%s the folder of Drive holds %q", when, got)
		}
	}
	check("before any conflict")
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = []byte("theirs") })
	fstest.Poll(t, env)
	check("after the conflict")
	if got := env.Names("/"); !slices.Contains(got, drivekinds.LostName) || !slices.Contains(got, drivekinds.MyDriveName) {
		t.Fatalf("the root of the mount lists %q, want Lost and Found beside My Drive", got)
	}
	env.Restart()
	check("after a restart")
	if !fstest.HasLost(env) {
		t.Fatal("after a restart Lost and Found is gone from the root of the mount")
	}
}
