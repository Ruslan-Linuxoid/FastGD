//go:build testhooks

package filesystem_test

import (
	"bytes"
	"context"
	"errors"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

const rebindSize = 64 << 10

func changeInTheWindow(t *testing.T, env *testenv.Env, at func(func()), id string, times int32, seed uint64) *[]byte {
	t.Helper()
	var calls atomic.Int32
	last := new([]byte)
	at(func() {
		n := calls.Add(1)
		if n > times {
			return
		}
		next := testenv.RandomBytes(rebindSize, seed+uint64(n))
		env.Emu.Update(id, func(f *driveemulator.File) { f.Content = next })
		fstest.Poll(t, env)
		*last = next
	})
	return last
}

func TestAnOpenOutdatedThreeTimesGetsEIOAndLeavesTheFile(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id := env.Emu.WriteFile(env.Emu.Root(), "f.bin", testenv.RandomBytes(rebindSize, 1971))
	at := fstest.AtStep(env, filesystem.OpenStep)
	env.Start()
	ino := env.MustResolve("f.bin").Ino
	last := changeInTheWindow(t, env, at, id, 3, 1972)
	_, err := env.FS.Files.Open(context.Background(), ino, syscall.O_WRONLY|syscall.O_TRUNC)
	if !errors.Is(err, syscall.EIO) {
		t.Fatalf("an open outdated three times got %v, want EIO", err)
	}
	if it := fstest.Item(t, env, "f.bin"); it.Size != rebindSize || it.Dirty {
		t.Fatalf("the failed open left the file %d bytes, changed here %v", it.Size, it.Dirty)
	}
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, *last) {
		t.Fatal("after the failed open the file reads other bytes than its last version")
	}

	fstest.WriteFile(t, env, "", "f.tmp", []byte("saved"))
	fstest.Rename(t, env, "", "f.tmp", "", "f.bin")
	if it := fstest.Item(t, env, "f.bin"); it.ID != id {
		t.Fatalf("after the failed open a save over the file gave it the fileId %s, want %s", it.ID, id)
	}
}

func TestAnOpenOutdatedTwiceGoesThrough(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id := env.Emu.WriteFile(env.Emu.Root(), "f.bin", testenv.RandomBytes(rebindSize, 1973))
	at := fstest.AtStep(env, filesystem.OpenStep)
	env.Start()
	last := changeInTheWindow(t, env, at, id, 2, 1974)
	fh, err := env.FS.Files.Open(context.Background(), env.MustResolve("f.bin").Ino, syscall.O_RDONLY)
	if err != nil {
		t.Fatalf("an open outdated twice got %v", err)
	}
	defer env.FS.Files.Release(fh)
	if got := fstest.MustRead(t, env, fh, 0, rebindSize); !bytes.Equal(got, *last) {
		t.Fatal("the open outdated twice reads other bytes than the last version")
	}
}

func TestAFollowOutdatedThreeTimesKeepsItsVersion(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	first := testenv.RandomBytes(rebindSize, 1975)
	id := env.Emu.WriteFile(env.Emu.Root(), "f.bin", first)
	at := fstest.AtStep(env, filesystem.OpenStep)
	env.Start()
	fh := fstest.OpenWriter(t, env, "f.bin", 0)
	defer env.FS.Files.Release(fh)
	if got := fstest.MustRead(t, env, fh, 0, rebindSize); !bytes.Equal(got, first) {
		t.Fatal("scenario not built: the handle reads other bytes than the first version")
	}
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = testenv.RandomBytes(rebindSize, 1976) })
	fstest.Poll(t, env)
	last := changeInTheWindow(t, env, at, id, 3, 1977)
	if got := fstest.MustRead(t, env, fh, 0, rebindSize); !bytes.Equal(got, first) {
		t.Fatal("a handle whose follow was outdated three times reads other bytes than its own version")
	}
	if got := fstest.MustRead(t, env, fh, 0, rebindSize); !bytes.Equal(got, *last) {
		t.Fatal("the next read with the window clean does not follow to the last version")
	}
}
