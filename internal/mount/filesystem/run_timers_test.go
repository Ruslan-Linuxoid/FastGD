//go:build testhooks

package filesystem_test

import (
	"context"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/quota"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func abouts(env *testenv.Env) int {
	n := 0
	for _, r := range env.Emu.Requests() {
		if r.Method == http.MethodGet && r.Path == "/drive/v3/about" {
			n++
		}
	}
	return n
}

func TestRunReachesEachOfItsTimers(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		env.CacheSize = fstest.Mib
		env.Start()
		fstest.WriteFile(t, env, "", "big.bin", testenv.RandomBytes(2*fstest.Mib, 5250))
		_, fh := fstest.CreateFile(t, env, "", "w.bin")
		fstest.Write(t, env, fh, 0, testenv.RandomBytes(4096, 5251))
		if size := fstest.Item(t, env, "w.bin").Size; size != 0 {
			t.Fatalf("scenario not built: a write reached the database before Run, size %d", size)
		}
		env.Emu.ResetRequests()
		ctx, stop := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			env.FS.Run(ctx)
			close(done)
		}()
		synctest.Wait()
		if n := abouts(env); n != 1 {
			t.Fatalf("the start of Run read the quota %d times, want once", n)
		}
		fstest.TickBothClocks(env, time.Second)
		synctest.Wait()
		if size := fstest.Item(t, env, "w.bin").Size; size != 4096 {
			t.Fatalf("a second into Run the database has the file being written of %d bytes, want 4096", size)
		}
		if n := len(env.Logs("dirty files take more than the cache limit")); n != 1 {
			t.Fatalf("a second into Run the dirty files past the limit warned %d times, want once", n)
		}

		fstest.TickBothClocks(env, quota.Interval-2*time.Second)
		synctest.Wait()
		before := abouts(env)
		fstest.TickBothClocks(env, 2*time.Second)
		synctest.Wait()
		if n := abouts(env) - before; n != 1 {
			t.Fatalf("the tick of quota.Interval read the quota %d times, want once", n)
		}
		env.FS.Files.Release(fh)
		stop()
		<-done
	})
}
