package upload

import (
	"context"
	"sync"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

const (
	minBackoff = 5 * time.Second
	maxBackoff = 15 * time.Minute

	md5Alarm = 3

	refusedTries = 5

	readyBatch = 100

	idLow  = 200
	idFill = 1000
)

func (f *Uploads) syncRound(ctx context.Context) int {
	var wg sync.WaitGroup
	n := f.StartRound(ctx, 0, &wg)
	wg.Wait()
	return n
}

func (f *Uploads) StartRound(ctx context.Context, emptyIdle time.Duration, running *sync.WaitGroup) int {

	switch left, err := f.rows.HasOps(); {
	case err != nil:
		f.log.Warn("read whether operations are left", "err", err)
	case !left:
		f.limits.LiftIdleRefusal()
	}
	if !f.seals.Ready() {

		return 0
	}
	ops := f.due(emptyIdle)
	for _, op := range ops {
		f.launch(ctx, op, running)
	}
	return len(ops)
}

func (f *Uploads) launch(ctx context.Context, op Op, running *sync.WaitGroup) {
	running.Go(func() {
		defer f.finished(op.Ino)
		t, err := f.actions.Acquire(ctx, false, actionqueue.Upload, actionqueue.File(uint64(op.Ino)))
		if err != nil {
			f.queue.requeue(op)
			return
		}
		defer t.Done()
		f.send(ctx, t, op)
	})
}

func recording(ctx context.Context, t *actionqueue.Ticket, ino stored.Ino, record func() error) error {
	c, err := t.Child(ctx, actionqueue.Record, actionqueue.File(uint64(ino)))
	if err != nil {
		return err
	}
	defer c.Done()
	return record()
}

func (f *Uploads) due(emptyIdle time.Duration) []Op {
	now := f.clock.Now()
	return f.queue.due(now, f.edits.Keeper.Busy(now, emptyIdle))
}

func (f *Uploads) finished(ino stored.Ino) {
	f.queue.sent(ino)
	f.conflicts.ForgetUnused(ino)
}
