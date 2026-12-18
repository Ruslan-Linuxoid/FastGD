//go:build testhooks

package foldercopy_test

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func TestATrashOfAPassWaitsForTheNamesOfItsFile(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := actionqueue.New()
		env, work, ino := fstest.QueuedWork(t, q)
		held, err := q.Acquire(t.Context(), true, actionqueue.Name, actionqueue.File(ino))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		if err := env.FS.TrashBelow(ctx, work, "a.txt"); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("a trash beside a held name gave %v", err)
		}
		held.Done()
		if _, err := env.Resolve("Work/a.txt"); err != nil {
			t.Fatalf("the file went while the trash waited: %v", err)
		}
		if err := env.FS.TrashBelow(t.Context(), work, "a.txt"); err != nil {
			t.Fatal(err)
		}
		if _, err := env.Resolve("Work/a.txt"); err == nil {
			t.Fatal("the file stays after its trash")
		}
	})
}

func TestAShelveOfAPassWaitsForTheUploadOfItsFile(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := actionqueue.New()
		env, work, ino := fstest.QueuedWork(t, q)
		upload, err := q.Acquire(t.Context(), false, actionqueue.Upload, actionqueue.File(ino))
		if err != nil {
			t.Fatal(err)
		}
		defer upload.Done()
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		wrote := false
		err = env.FS.ShelveWritten(ctx, work, "a.txt", func() error {
			wrote = true
			return nil
		})
		if !errors.Is(err, context.DeadlineExceeded) || wrote {
			t.Fatalf("a shelve beside an upload gave %v and wrote %v", err, wrote)
		}
	})
}

func TestATrashOfAPassLeavesAFileThatMovedMeanwhile(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := actionqueue.New()
		env, work, ino := fstest.QueuedWork(t, q)
		held, err := q.Acquire(t.Context(), true, actionqueue.Name, actionqueue.File(ino))
		if err != nil {
			t.Fatal(err)
		}
		trashed := make(chan error, 1)
		go func() { trashed <- env.FS.TrashBelow(t.Context(), work, "a.txt") }()

		time.Sleep(200 * time.Millisecond)
		fstest.Rename(t, env, "Work", "a.txt", "", "moved.txt")
		held.Done()
		if err := <-trashed; err != nil {
			t.Fatal(err)
		}
		if _, err := env.Resolve("moved.txt"); err != nil {
			t.Fatalf("the trash of a pass took the file that moved out of its folder: %v", err)
		}
	})
}

func TestATrashOfAPassLeavesAFileThatTookThePathMeanwhile(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := actionqueue.New()
		env, work, ino := fstest.QueuedWork(t, q)
		fstest.WriteFile(t, env, "", "other.txt", []byte("other"))
		held, err := q.Acquire(t.Context(), true, actionqueue.Name, actionqueue.File(ino))
		if err != nil {
			t.Fatal(err)
		}
		trashed := make(chan error, 1)
		go func() { trashed <- env.FS.TrashBelow(t.Context(), work, "a.txt") }()
		for deadline := time.Now().Add(10 * time.Second); q.Waiting() == 0; runtime.Gosched() {
			if time.Now().After(deadline) {
				held.Done()
				t.Fatal("the trash never stood in the queue")
			}
		}
		fstest.Rename(t, env, "Work", "a.txt", "", "moved.txt")
		fstest.Rename(t, env, "", "other.txt", "Work", "a.txt")
		held.Done()
		if err := <-trashed; err != nil {
			t.Fatal(err)
		}
		if got := fstest.ReadAll(t, env, "Work/a.txt"); string(got) != "other" {
			t.Fatalf("the trash of a pass took the file that took the path meanwhile: Work/a.txt reads %q", got)
		}
	})
}
