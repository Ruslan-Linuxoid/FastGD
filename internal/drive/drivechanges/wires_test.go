//go:build testhooks

package drivechanges_test

import (
	"context"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestThePollGoesAsOftenAsTheDaemonIsTold(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		env.Tune = func(o *filesystem.Options) { o.Tune.PollEvery = time.Minute }
		env.Start()
		ctx, stop := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			env.FS.Run(ctx)
			close(done)
		}()
		t.Cleanup(func() {
			stop()
			<-done
		})
		fstest.TickBothClocks(env, 2*time.Second)
		before := fstest.ChangesPages(env)
		fstest.TickBothClocks(env, 50*time.Second)
		if n := fstest.ChangesPages(env) - before; n != 0 {
			t.Fatalf("Drive was asked for changes %d times within 50 seconds, want none before the minute", n)
		}
		fstest.TickBothClocks(env, 15*time.Second)
		if fstest.ChangesPages(env) == before {
			t.Fatal("Drive was not asked for changes once the minute passed")
		}
	})
}
