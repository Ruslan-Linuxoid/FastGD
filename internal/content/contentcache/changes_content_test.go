//go:build testhooks

package contentcache_test

import (
	"bytes"
	"context"
	"slices"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestChangedFileReadsTheNewVersionWhole(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	emu := env.Emu
	oldBytes := testenv.RandomBytes(2*fstest.Big, 20)
	id := emu.WriteFile(emu.Root(), "f.bin", oldBytes)
	env.Start()
	fstest.ReadAll(t, env, "f.bin")

	newBytes := testenv.RandomBytes(3*fstest.Big+7, 21)
	emu.Update(id, func(f *driveemulator.File) { f.Content = newBytes })
	fstest.Poll(t, env)
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, newBytes) {
		t.Fatal("the changed file does not read as its new version")
	}
}

func TestOpenHandleKeepsItsVersion(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	emu := env.Emu
	oldBytes := testenv.RandomBytes(2*fstest.Big, 22)
	id := emu.WriteFile(emu.Root(), "f.bin", oldBytes)
	env.Start()
	old := fstest.OpenFile(t, env, "f.bin")
	fstest.MustRead(t, env, old, 0, 4096)

	newBytes := testenv.RandomBytes(50, 23)
	emu.Update(id, func(f *driveemulator.File) { f.Content = newBytes })
	fstest.Poll(t, env)

	if got := fstest.MustRead(t, env, old, 100, 100); !bytes.Equal(got, oldBytes[100:200]) {
		t.Fatal("an old handle does not read the version it opened from the cache")
	}
	_, err := env.FS.Files.Read(context.Background(), old, fstest.Big+5, make([]byte, 100))
	testenv.RequireErrno(t, err, syscall.EIO)

	fresh := fstest.OpenFile(t, env, "f.bin")
	if got := fstest.MustRead(t, env, fresh, 0, 100); !bytes.Equal(got, newBytes) {
		t.Fatal("a new handle does not read the new version")
	}
}

func TestOpenHandleOfARemovedFileReadsWhatWasCached(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	emu := env.Emu
	content := testenv.RandomBytes(fstest.Big+10, 26)
	id := emu.WriteFile(emu.Root(), "f.bin", content)
	env.Start()
	fh := fstest.OpenFile(t, env, "f.bin")
	fstest.MustRead(t, env, fh, 0, 10)

	emu.Delete(id)
	fstest.Poll(t, env)
	if _, err := env.Resolve("f.bin"); err != syscall.ENOENT {
		t.Fatalf("removed file resolves: %v", err)
	}
	if got := fstest.MustRead(t, env, fh, 20, 10); !bytes.Equal(got, content[20:30]) {
		t.Fatal("the open handle lost the cached content of a removed file")
	}
	_, err := env.FS.Files.Read(context.Background(), fh, fstest.Big+1, make([]byte, 5))
	testenv.RequireErrno(t, err, syscall.EIO)
}

func TestRenameInDriveKeepsTheCachedContent(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		content := testenv.RandomBytes(40<<10, 540)
		id := env.Emu.WriteFile(env.Emu.Root(), "old.txt", content)
		env.Start()
		fstest.ReadClosed(t, env, "old.txt")
		ino := env.MustResolve("old.txt").Ino
		rec := &fstest.Recorder{}
		env.FS.SetNotifier(rec)
		env.Emu.Update(id, func(f *driveemulator.File) { f.Name = "new.txt" })
		fstest.Poll(t, env)
		if !slices.Contains(rec.Inodes, fstest.FmtInode(ino, false)) ||
			slices.Contains(rec.Inodes, fstest.FmtInode(ino, true)) {
			t.Fatalf("the rename told the kernel %q, want the attributes alone", rec.Inodes)
		}
		env.Emu.SetOffline(true)
		if got := fstest.ReadAll(t, env, "new.txt"); !bytes.Equal(got, content) {
			t.Fatal("after the rename the file does not read from the cache")
		}
	})
}
