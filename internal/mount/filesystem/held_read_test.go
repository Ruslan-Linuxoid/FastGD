//go:build testhooks

package filesystem_test

import (
	"context"
	"errors"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func TestAnOpenReadsItsFileOnlyHeldInTheQueue(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	q := actionqueue.New()
	env.Tune = func(o *filesystem.Options) { o.Queue = q }
	env.Start()
	ino, fh := fstest.CreateFile(t, env, "", "a.txt")
	env.FS.Files.Release(fh)
	applying, err := q.Acquire(context.Background(), false, actionqueue.Apply, actionqueue.File(ino))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if fh, err := env.FS.Files.Open(ctx, ino, syscall.O_RDONLY); !errors.Is(err, syscall.EINTR) {
		t.Fatalf("an open interrupted while a poll applies: handle %d, %v", fh, err)
	}
	applying.Done()
	if err := q.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fh, err := env.FS.Files.Open(context.Background(), ino, syscall.O_RDONLY); !errors.Is(err, syscall.EIO) {
		t.Fatalf("an open after the queue stopped: handle %d, %v", fh, err)
	}
}
