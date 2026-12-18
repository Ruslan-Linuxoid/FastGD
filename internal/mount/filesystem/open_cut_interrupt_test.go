//go:build testhooks

package filesystem_test

import (
	"context"
	"errors"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestAnOpenToCutDuringAPollIsInterrupted(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		env, _ := fstest.FromDrive(t, fstest.MixedSize, 1941)
		fstest.WithoutRevision(t, env)
		id := fstest.Item(t, env, "f.bin").ID
		fstest.SwapAtCut(env, id, 1942)
		release := env.FS.HoldPoll()
		var once sync.Once
		defer once.Do(release)

		_, _ = fstest.TryRead(env, fstest.OpenFile(t, env, "f.bin"), fstest.MixedSize)
		testenv.WaitUntil(t, func() bool { return fstest.MetaGets(env, id) > 0 })
		before := env.FS.Waiting()
		ino := env.MustResolve("f.bin").Ino
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() {
			fh, err := env.FS.Files.Open(ctx, ino, syscall.O_WRONLY|syscall.O_TRUNC)
			if err == nil {
				env.FS.Files.Release(fh)
			}
			done <- err
		}()

		testenv.WaitUntil(t, func() bool { return env.FS.Waiting() > before })
		cancel()
		select {
		case err := <-done:
			if !errors.Is(err, syscall.EINTR) {
				t.Fatalf("the interrupted open got %v, want EINTR", err)
			}
		case <-time.After(2 * time.Second):
			once.Do(release)
			t.Logf("once the poll was over the open got %v", <-done)
			t.Fatal("the interrupted open waited for the poll")
		}
		if it := fstest.Item(t, env, "f.bin"); it.Size != fstest.MixedSize || it.Dirty {
			t.Fatalf("after the interrupted open the file is %d bytes, changed here %v; want %d, not changed", it.Size,
				it.Dirty, fstest.MixedSize)
		}
		once.Do(release)
		requireCutByAnOpen(t, env, ino)
	})
}

func requireCutByAnOpen(t *testing.T, env *testenv.Env, ino uint64) {
	t.Helper()
	fh, err := env.FS.Files.Open(context.Background(), ino, syscall.O_WRONLY|syscall.O_TRUNC)
	if err != nil {
		t.Fatal(err)
	}
	env.FS.Files.Release(fh)
	if size := env.MustResolve("f.bin").Size; size != 0 {
		t.Fatalf("after the open that cut it the file is %d bytes", size)
	}
}
