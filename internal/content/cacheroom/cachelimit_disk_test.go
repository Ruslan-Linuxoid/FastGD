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

func TestWriteThatLeavesTheDiskTooFullGetsNoSpace(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {

		const least = 400 * fstest.Mib
		var free atomic.Int64
		free.Store(4 << 30)
		env.Tune = func(o *filesystem.Options) {
			o.Room.MinFree = least
			o.Room.Disk = fstest.DiskFunc(func() (int64, error) { return free.Load(), nil })
		}
		content := fstest.Files(env, 1, 128*fstest.Kib)
		env.Start()
		fstest.WriteFile(t, env, "", "mine.txt", []byte("before"))
		if got := fstest.ReadClosed(t, env, "f0"); !bytes.Equal(got, content[0]) {
			t.Fatal("scenario not built: the cached file reads different")
		}

		free.Store(least - 200*fstest.Kib)
		fstest.TickBothClocks(env, time.Second)

		fh := fstest.OpenWriter(t, env, "mine.txt", 0)
		defer env.FS.Files.Release(fh)
		if _, err := env.FS.Files.Write(context.Background(), fh, 0, make([]byte, 64*fstest.Kib)); err != syscall.ENOSPC {
			t.Fatalf("a write that leaves the disk too full got %v, want ENOSPC", err)
		}
		if a := env.MustResolve("mine.txt"); a.Size != 6 {
			t.Fatalf("the refused write left the file with %d bytes", a.Size)
		}
		if got := fstest.ReadAll(t, env, "mine.txt"); string(got) != "before" {
			t.Fatalf("the refused write left %q in the file", got)
		}
		_, lock := fstest.CreateFile(t, env, "", ".~lock.mine.txt#")
		defer env.FS.Files.Release(lock)
		if _, err := env.FS.Files.Write(context.Background(), lock, 0, make([]byte, 64*fstest.Kib)); err != syscall.ENOSPC {
			t.Fatalf("a write into a service file got %v, want ENOSPC", err)
		}
		if len(env.Logs("no room")) == 0 {
			t.Fatal("the log does not tell of the write that got no room")
		}

		if got := fstest.ReadClosed(t, env, "f0"); !bytes.Equal(got, content[0]) {
			t.Fatal("the cached file does not read with the disk nearly full")
		}
		fstest.Rename(t, env, "", "mine.txt", "", "renamed.txt")

		free.Store(least - 100*fstest.Kib)
		fstest.TickBothClocks(env, time.Second)
		if _, err := env.FS.Files.Write(context.Background(), fh, 0, make([]byte, 8*fstest.Kib)); err != nil {
			t.Fatalf("a write that fits with what may be evicted got %v", err)
		}

		free.Store(4 << 30)
		fstest.TickBothClocks(env, time.Second)
		if _, err := env.FS.Files.Write(context.Background(), lock, 0, make([]byte, 64*fstest.Kib)); err != nil {
			t.Fatalf("a write with room on the disk got %v", err)
		}
	})
}

func TestDirtyFilesPastTheLimitCountByTheirDisk(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.CacheSize = fstest.Mib
	env.Emu.WriteFile(env.Emu.Root(), "f.bin", testenv.RandomBytes(4*fstest.Mib, 212))
	env.Start()

	fstest.ChangedUnfetched(t, env)
	fh := fstest.OpenWriter(t, env, "f.bin", 0)
	fstest.Write(t, env, fh, 8192, testenv.RandomBytes(4096, 213))
	env.FS.Files.Release(fh)
	if it := fstest.Item(t, env, "f.bin"); !it.Dirty || it.Size != 4*fstest.Mib || fstest.Du(t, env) > 64*fstest.Kib {
		t.Fatalf("scenario not built: the file is dirty %v, of %d bytes, the cache takes %d on disk",
			it.Dirty, it.Size, fstest.Du(t, env))
	}
	env.FS.WarnDirtyOver()
	if lines := env.Logs("dirty files take more than the cache limit"); len(lines) != 0 {
		t.Fatalf("a page written into a large file warns of the limit: %q", lines)
	}
}
