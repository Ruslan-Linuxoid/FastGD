//go:build testhooks

package cacheroom_test

import (
	"bytes"
	"context"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestADownloadDoesNotWaitForTheRoomDirtyFilesTake(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		env.CacheSize = fstest.Mib
		content := fstest.Files(env, 1, 300*fstest.Kib)
		env.Start()
		fstest.WriteFile(t, env, "", "dirty.bin", testenv.RandomBytes(900*fstest.Kib, 212))
		start := time.Now()
		if got := fstest.ReadClosed(t, env, "f0"); !bytes.Equal(got, content[0]) {
			t.Fatal("the file reads different")
		}
		if took := time.Since(start); took > time.Second {
			t.Fatalf("the read took %v with a dirty file in the cache", took)
		}

		time.Sleep(fstest.EvictionTime)
		if fstest.Cached(t, env, "f0") != 300*fstest.Kib {
			t.Fatal("the clean file was evicted for the room a dirty file takes")
		}
	})
}

func TestADiskNearlyFullStopsDownloads(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		var free atomic.Int64
		free.Store(10 << 30)
		env.Tune = func(o *filesystem.Options) {
			o.Room.Disk = fstest.DiskFunc(func() (int64, error) { return free.Load(), nil })
		}
		content := fstest.Files(env, 2, 64*fstest.Kib)
		env.Start()
		fstest.ReadClosed(t, env, "f0")

		free.Store(499 << 20)
		fstest.TickBothClocks(env, time.Second)
		env.Emu.ResetRequests()
		fh := fstest.OpenFile(t, env, "f1")
		start := time.Now()
		if _, err := env.FS.Files.Read(context.Background(), fh, 0, make([]byte, 4096)); err != syscall.EIO {
			t.Fatalf("a read of what is not cached, with the disk nearly full, got %v, want EIO", err)
		}
		if took := time.Since(start); took != 0 || len(fstest.MediaRanges(env)) != 0 {
			t.Fatalf("the refusal took %v and asked Drive %v", took, fstest.MediaRanges(env))
		}
		if len(env.Logs("nearly full: nothing is downloaded")) != 1 {
			t.Fatal("the log does not warn of the disk")
		}

		if got := fstest.ReadAll(t, env, "f0"); !bytes.Equal(got, content[0]) {
			t.Fatal("the cached file reads different")
		}
		_, made := fstest.CreateFile(t, env, "", "new.bin")
		if _, err := env.FS.Files.Write(context.Background(), made, 0,
			[]byte("written with the disk nearly full")); err != syscall.ENOSPC {
			t.Fatalf("a write with the disk nearly full got %v, want ENOSPC", err)
		}
		env.FS.Files.Release(made)
		free.Store(600 << 20)
		fstest.TickBothClocks(env, time.Second)

		w := fstest.OpenWriter(t, env, "f1", 0)
		fstest.Write(t, env, w, 100, []byte("edit"))
		env.FS.Files.Release(w)
		copy(content[1][100:], "edit")
		if got := fstest.ReadAll(t, env, "f1"); !bytes.Equal(got, content[1]) {
			t.Fatal("with room on the disk again the file does not read")
		}
	})
}
