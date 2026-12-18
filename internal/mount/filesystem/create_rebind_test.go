//go:build testhooks

package filesystem_test

import (
	"runtime"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func TestAFileMadeWhileItsFolderTakesItsFileIDIsShown(t *testing.T) {
	t.Parallel()
	q := actionqueue.New()
	env, _, _ := fstest.QueuedWork(t, q)
	fstest.Mkdir(t, env, "Work", "sub")
	sub := env.MustResolve("Work/sub")
	row, err := env.FS.Store().ByIno(stored.Ino(sub.Ino))
	if err != nil {
		t.Fatal(err)
	}
	chain, err := filetree.Chain(env.FS.Store(), row.ID)
	if err != nil {
		t.Fatal(err)
	}
	held, err := q.Acquire(t.Context(), true, actionqueue.Apply, actionqueue.Subtree(chain...))
	if err != nil {
		t.Fatal(err)
	}
	made := make(chan error, 1)
	go func() {
		_, _, err := env.FS.Files.Create(sub.Ino, "b.txt", syscall.O_WRONLY)
		made <- err
	}()
	for q.Waiting() == 0 {
		runtime.Gosched()
	}
	if _, err := env.FS.GiveID(sub.Ino); err != nil {
		t.Fatalf("scenario not built: the folder takes no fileId: %v", err)
	}
	held.Done()
	if err := <-made; err != nil {
		t.Fatalf("scenario not built: the create fails: %v", err)
	}
	if _, err := env.Resolve("Work/sub/b.txt"); err != nil {
		t.Fatalf("a file made while its folder takes its fileId is not shown: %v", err)
	}
}
