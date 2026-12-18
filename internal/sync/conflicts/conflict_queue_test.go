//go:build testhooks

package conflicts_test

import (
	"errors"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func TestAFileRemovedDuringAShelveIsForgottenAfterIt(t *testing.T) {
	t.Parallel()
	q := actionqueue.New()
	env, work, _ := fstest.QueuedWork(t, q)
	fstest.WriteFile(t, env, "Work", "b.txt", []byte("made here"))
	ino := env.MustResolve("Work/b.txt").Ino
	stop := errors.New("the pass stops")
	if err := env.FS.ShelveWritten(t.Context(), work, "b.txt", func() error {
		fstest.Unlink(t, env, "Work", "b.txt")
		return stop
	}); !errors.Is(err, stop) {
		t.Fatalf("scenario not built: the shelve ended with %v", err)
	}
	if _, err := env.FS.Store().ByIno(stored.Ino(ino)); err == nil {
		t.Fatal("a file made here and removed during a shelve stays after it")
	}
}
