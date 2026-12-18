//go:build testhooks

package drivechanges_test

import (
	"context"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestAPollThatKeepsFailingHoldsUpNeitherTheQuotaNorTheProbe(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		env.Emu.SetQuota(15<<30, 4<<30)
		env.Start()
		env.Emu.Limits.FailPath("/drive/v3/changes", 503, "backendError")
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

		free := func() int64 {
			_, free := env.FS.Nodes.StatFs()
			return (free + 1<<29) >> 30
		}

		pass := func(d time.Duration) {
			t.Helper()
			before := fstest.ChangesPages(env)
			fstest.TickBothClocks(env, d)
			if fstest.ChangesPages(env) == before {
				t.Fatal("scenario not built: the poll was not tried in this stretch")
			}
		}
		pass(3 * time.Second)
		if free() != 11 {
			t.Fatalf("three seconds after the start the mount shows %d GiB free, want the quota of Drive", free())
		}

		env.Emu.SetQuota(15<<30, 5<<30)
		fstest.WriteFile(t, env, "", "f.txt", []byte("content"))
		pass(10 * time.Second)
		if it := fstest.Item(t, env, "f.txt"); it.Dirty {
			t.Fatal("scenario not built: the file did not go to Drive")
		}
		if free() != 10 {
			t.Fatalf("ten seconds after an upload the mount shows %d GiB free, want the quota as it is now", free())
		}

		env.Emu.SetQuota(15<<30, 6<<30)
		pass(5*time.Minute + time.Second)
		if free() != 9 {
			t.Fatalf("five minutes on the mount shows %d GiB free, want the quota as it is now", free())
		}

		env.Emu.SetOffline(true)
		fstest.TickBothClocks(env, 5*time.Minute+time.Second)
		if !env.Drive.Offline() {
			t.Fatal("scenario not built: the client does not know the network is down")
		}
		env.Emu.SetOffline(false)

		fstest.TickBothClocks(env, 6*time.Second)
		if env.Drive.Offline() {
			t.Fatal("six seconds after the network came back the client still takes it for down")
		}
	})
}
