//go:build testhooks

package cacheroom_test

import (
	"context"
	"errors"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestAWriteInTheWindowOfAPollWeighsTheRoomOfTheNewVersion(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		env := testenv.New(t)
		window := fstest.InPollWindow(env)
		var free atomic.Int64
		free.Store(501 << 20)
		tune := env.Tune
		env.Tune = func(o *filesystem.Options) {
			tune(o)
			o.Room.Disk = fstest.DiskFunc(func() (int64, error) { return free.Load(), nil })
		}
		id := env.Emu.WriteFile(env.Emu.Root(), "f.bin", testenv.RandomBytes(64<<10, 1964))
		env.Start()
		fh := fstest.OpenWriter(t, env, "f.bin", 0)
		defer env.FS.Files.Release(fh)
		env.Emu.Update(id, func(f *driveemulator.File) { f.Content = testenv.RandomBytes(8<<20, 1965) })
		var err error
		wait := window(func() { _, err = env.FS.Files.Write(context.Background(), fh, 0, []byte("edit")) })
		fstest.Poll(t, env)
		wait()
		if !errors.Is(err, syscall.ENOSPC) {
			t.Fatalf("the write in the window of the poll got %v, want ENOSPC for the room of the new version", err)
		}
	})
}

func TestACutInTheWindowOfAPollTakesTheRightsOfTheNewVersion(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		env := testenv.New(t)
		window := fstest.InPollWindow(env)
		id := env.Emu.WriteFile(env.Emu.Root(), "f.bin", testenv.RandomBytes(64<<10, 1966))
		env.Start()
		ino := env.MustResolve("f.bin").Ino
		env.Emu.Update(id, func(f *driveemulator.File) {
			f.Content = testenv.RandomBytes(64<<10, 1967)
			f.CannotDownload = true
		})
		var err error
		wait := window(func() { err = env.FS.Files.Truncate(context.Background(), ino, 100) })
		fstest.Poll(t, env)
		wait()
		if !errors.Is(err, syscall.EACCES) {
			t.Fatalf("the cut in the window of the poll got %v, want EACCES for the rights of the new version", err)
		}
	})
}
