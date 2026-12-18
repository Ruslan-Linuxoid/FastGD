//go:build testhooks

package conflicts_test

import (
	"bytes"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestLostAndFoundIsOnlyHere(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id, local := fstest.Report(t, env)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = []byte("theirs") })
	fstest.Poll(t, env)
	as := fstest.RequireShelved(t, env, "Reports/2026", "a", ".odt", local)
	in := fstest.LostDir + "/Reports/2026"

	if _, _, err := env.FS.Files.Create(env.MustResolve(in).Ino, "new.txt", syscall.O_WRONLY); err != syscall.EPERM {
		t.Fatalf("a create in Lost and Found got %v, want EPERM", err)
	}
	if _, err := env.FS.Files.Mkdir(env.MustResolve(fstest.LostDir).Ino, "dir"); err != syscall.EPERM {
		t.Fatalf("a mkdir in Lost and Found got %v, want EPERM", err)
	}
	if err := env.FS.Names.Rename(env.MustResolve("Reports/2026").Ino, "a.odt", env.MustResolve(in).Ino, "a.odt",
		0); err != syscall.EPERM {
		t.Fatalf("a move into Lost and Found got %v, want EPERM", err)
	}

	for _, to := range []string{"", "Reports"} {
		if err := env.FS.Names.Rename(env.MustResolve("/").Ino, drivekinds.LostName, env.MustResolve(to).Ino, "mine",
			0); err != syscall.EPERM {
			t.Fatalf("a rename of Lost and Found into %q got %v, want EPERM", to, err)
		}
	}

	env.Emu.ResetRequests()
	fstest.Rename(t, env, in, as, "Reports", "mine.odt")
	fstest.RequireNoLost(t, env)
	fstest.UploadAll(t, env)
	if f := fstest.InDrive(t, env, "Reports", "mine.odt"); !bytes.Equal(f.Content, local) || f.ID == id {
		t.Fatal("the file taken out of Lost and Found is not in Drive as a new file")
	}
	if f, _ := env.Emu.Get(id); string(f.Content) != "theirs" {
		t.Fatal("Drive's version of the file changed")
	}
}

func TestFileDeletedInLostAndFoundIsThrownAway(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id, local := fstest.Report(t, env)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = []byte("theirs") })
	fstest.Poll(t, env)
	as := fstest.RequireShelved(t, env, "Reports/2026", "a", ".odt", local)
	env.Emu.ResetRequests()
	if err := env.FS.Names.Unlink(env.MustResolve(fstest.LostDir+"/Reports/2026").Ino, as); err != nil {
		t.Fatal(err)
	}

	fstest.RequireNoLost(t, env)
	fstest.UploadAll(t, env)
	if n := fstest.WritesToDrive(env); n != 0 {
		t.Fatalf("%d requests changed Drive", n)
	}
	if n := fstest.LostFiles(t, env); n != 0 {
		t.Fatalf("status counts %d files in Lost and Found", n)
	}
}
