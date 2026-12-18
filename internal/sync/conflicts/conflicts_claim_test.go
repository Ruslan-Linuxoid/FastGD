//go:build testhooks

package conflicts_test

import (
	"bytes"
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestASettlingOfAClaimedFileHasNoSecondOneBeside(t *testing.T) {
	t.Parallel()
	for name, viaPoll := range map[string]bool{"a round beside a poll": true, "a poll beside a round": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				requireOneSettling(t, viaPoll)
			})
		})
	}
}

func requireOneSettling(t *testing.T, viaPoll bool) {
	t.Helper()
	env := testenv.New(t)
	var armed, ran atomic.Bool
	other := make(chan struct{})
	beside := func() {
		if viaPoll {
			env.FS.SyncOnce(context.Background())
		} else if err := env.FS.PollChanges(context.Background()); err != nil {
			t.Error(err)
		}
		close(other)
	}
	env.Tune = func(o *filesystem.Options) { o.Fault = atFirstShelveStep(&armed, &ran, other, beside) }
	id, local := fstest.Report(t, env)
	theirs := testenv.RandomBytes(10000, 403)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = theirs })
	armed.Store(true)
	if viaPoll {
		fstest.Poll(t, env)
	} else {
		env.Clock.Advance(20 * time.Minute)
		env.FS.SyncOnce(context.Background())
	}
	if !ran.Load() {
		t.Fatal("scenario not built: nothing went into Lost and Found")
	}
	<-other
	fstest.RequireShelved(t, env, "Reports/2026", "a", ".odt", local)
	if n := fstest.WritesToDrive(env); n != 0 {
		t.Fatalf("%d requests changed Drive", n)
	}
	if f, _ := env.Emu.Get(id); !bytes.Equal(f.Content, theirs) {
		t.Fatal("Drive's version changed")
	}
}

func atFirstShelveStep(armed, ran *atomic.Bool, other <-chan struct{}, beside func()) func(string) error {
	return func(step string) error {
		if step != filesystem.ShelveSteps()[0] || !armed.Load() || ran.Swap(true) {
			return nil
		}
		go beside()

		select {
		case <-other:
		case <-time.After(2 * time.Second):
		}
		return nil
	}
}

func TestAPollLeavesAFileWhoseUploadIsOnItsWay(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id, _ := fstest.Report(t, env)
		release := env.Emu.HoldUploads()
		env.Clock.Advance(20 * time.Minute)
		done := make(chan struct{})
		go func() {
			env.FS.SyncOnce(context.Background())
			close(done)
		}()
		testenv.WaitUntil(t, func() bool { return env.Emu.UploadsWaiting() > 0 })
		env.Emu.Update(id, func(f *driveemulator.File) { f.Content = testenv.RandomBytes(10000, 403) })
		fstest.Poll(t, env)
		_, err := env.Resolve(fstest.LostDir + "/Reports/2026")
		release()
		<-done
		if err == nil {
			t.Fatal("the poll settled the file beside its upload: it lies in Lost and Found")
		}
	})
}

func TestAPollBesideAnUploadOnItsWayKeepsBothVersions(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id, local := fstest.Report(t, env)
		release := env.Emu.HoldUploads()
		env.Clock.Advance(20 * time.Minute)
		done := make(chan struct{})
		go func() {
			env.FS.SyncOnce(context.Background())
			close(done)
		}()
		testenv.WaitUntil(t, func() bool { return env.Emu.UploadsWaiting() > 0 })
		theirs := testenv.RandomBytes(10000, 403)
		env.Emu.Update(id, func(f *driveemulator.File) { f.Content = theirs })
		fstest.Poll(t, env)
		release()
		<-done
		env.Clock.Advance(20 * time.Minute)
		env.FS.SyncOnce(context.Background())
		fstest.Poll(t, env)
		if f, _ := env.Emu.Get(id); !bytes.Equal(f.Content, theirs) {
			t.Fatal("the version from elsewhere is not under the name in Drive")
		}
		fstest.RequireShelved(t, env, "Reports/2026", "a", ".odt", local)
	})
}
