//go:build testhooks

package filesystem_test

import (
	"context"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestDrainWaitsForWhatIsUnderWayAndStartsNothing(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		env.Start()
		ctx, stop := context.WithCancel(context.Background())
		ran := make(chan struct{})
		go func() {
			env.FS.Run(ctx)
			close(ran)
		}()
		t.Cleanup(func() {
			stop()
			<-ran
		})
		release := env.Emu.HoldUploads()
		fstest.WriteFile(t, env, "", "under way.txt", []byte("under way"))
		testenv.WaitUntil(t, func() bool {
			fstest.TickBothClocks(env, time.Second)
			return env.Emu.UploadsWaiting() == 1
		})
		if env.FS.Drain(100 * time.Millisecond) {
			t.Fatal("the stop told that all ended while Drive holds an upload")
		}
		fstest.WriteFile(t, env, "", "later.txt", []byte("later"))
		drained := make(chan bool)
		go func() { drained <- env.FS.Drain(10 * time.Second) }()
		release()
		if !<-drained {
			t.Fatal("the stop did not see the upload end")
		}
		if f := fstest.InDrive(t, env, "under way.txt"); string(f.Content) != "under way" {
			t.Fatalf("the upload under way at the stop reached Drive as %q", f.Content)
		}

		fstest.TickBothClocks(env, 3*time.Second)
		if _, ok := env.Emu.ByPath("later.txt"); ok {
			t.Fatal("an upload started after the stop began")
		}
		if it := fstest.Item(t, env, "later.txt"); !it.Dirty {
			t.Fatal("the file written during the stop does not wait for Drive")
		}
	})
}
