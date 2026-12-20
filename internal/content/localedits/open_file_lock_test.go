//go:build testhooks

package localedits_test

import (
	"context"
	"errors"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestAFileLockedForLongHoldsNoOtherFile(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	fstest.WriteFile(t, env, "", "other.txt", []byte("other"))
	other := env.MustResolve("other.txt").Ino
	slow, fh := fstest.CreateFile(t, env, "", "slow.bin")
	fstest.Write(t, env, fh, 0, []byte("slow"))
	env.FS.Files.Release(fh)
	release := holdState(t, env, fstest.Item(t, env, "slow.bin").Item)
	held := true
	defer func() {
		if held {
			release()
		}
	}()

	env.Clock.Advance(20 * time.Minute)
	if n := env.FS.SyncOnce(context.Background()); n != 1 {
		t.Errorf("the round took %d uploads, want that of the other file alone", n)
	}
	fstest.InDrive(t, env, "other.txt")
	env.FS.SaveSizes()

	slowState := env.FS.Edits().Keeper.State(fstest.Item(t, env, "slow.bin").Item)
	waits := make(chan struct{})
	var once sync.Once
	env.FS.Edits().Keeper.OnFound(func(st *editstate.State) {
		if st == slowState {
			once.Do(func() { close(waits) })
		}
	})
	opened := make(chan uint64)
	go func() {
		again, err := env.FS.Files.Open(context.Background(), slow, syscall.O_WRONLY)
		if err != nil {
			t.Errorf("open: %v", err)
		}
		opened <- again
	}()
	<-waits
	if _, err := env.FS.Nodes.GetAttr(other); err != nil {
		t.Error(err)
	}
	env.Names("")
	select {
	case <-opened:
		t.Fatal("scenario not built: the open of the locked file did not wait")
	default:
	}

	release()
	held = false
	env.FS.Files.Release(<-opened)
	fstest.UploadAll(t, env)
	fstest.InDrive(t, env, "slow.bin")
}

func holdState(t *testing.T, env *testenv.Env, it stored.Item) (release func()) {
	t.Helper()
	locked, goOn, done := make(chan struct{}), make(chan struct{}), make(chan error)
	go func() {
		done <- env.FS.Edits().Recorder.TakeRemote(it, func() error {
			close(locked)
			<-goOn
			return errHeld
		})
	}()
	<-locked
	return func() {
		close(goOn)
		if err := <-done; !errors.Is(err, errHeld) {
			t.Errorf("the held take ended with %v", err)
		}
	}
}

var errHeld = errors.New("the state was held by the test")
