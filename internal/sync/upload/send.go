package upload

import (
	"context"
	"errors"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func (f *Uploads) send(ctx context.Context, t *actionqueue.Ticket, op Op) {
	done := func() {
		f.retries.forget(op.ID)
		if err := f.rows.doneOp(op); err != nil {
			f.log.Error("finish an operation", "id", op.ID, "err", err)
		}
	}
	it, ok := f.itemOf(op, done)
	if !ok {
		return
	}
	it, err := f.withFileID(ctx, it)

	unsent := err != nil
	kind, started := kindOf(it), f.clock.Now()
	if err == nil && it.NeverTried() {

		err = f.rows.markCreateTried(it.Ino)
		it.CreateTried = true
	}
	if err == nil {
		err = f.reconcileCounting(ctx, t, op, it)
	}
	if err == nil {
		f.retries.passed(kind)
		SignedIn(f.limits, f.rows, f.log)
		done()
		return
	}
	if ctx.Err() != nil {
		f.queue.requeue(op)
		return
	}
	f.failed(ctx, sendFailure{op: op, it: it, err: err, unsent: unsent, kind: kind, started: started}, done)
}

func (f *Uploads) withFileID(ctx context.Context, it stored.Item) (stored.Item, error) {
	if drivekinds.IsLocalKey(it.ID) && it.Standing() != stored.OnlyHere {
		return f.ids.Give(ctx, it)
	}
	return it, nil
}

func (f *Uploads) reconcileCounting(ctx context.Context, t *actionqueue.Ticket, op Op, it stored.Item) error {

	noted := false

	tries := driveapi.OnRetry(driveapi.Deferring(ctx), func(err error, wait time.Duration) {
		noted = true
		if serr := f.rows.noteTry(op, op.Attempts+1, f.clock.Now().Add(wait), err.Error()); serr != nil {
			f.log.Error("save upload failure", "id", it.ID, "err", serr)
		}
	})
	err := f.reconcile(tries, t, it)
	if err == nil && noted {

		if serr := f.rows.takeBackTry(op); serr != nil {
			f.log.Error("save upload failure", "id", it.ID, "err", serr)
		}
	}
	return err
}

func (f *Uploads) itemOf(op Op, done func()) (stored.Item, bool) {

	if err := f.rows.settle(op.Ino); err != nil {
		f.log.Error("settle an item before its request", "ino", op.Ino, "err", err)
	}
	it, err := f.store.ByIno(op.Ino)
	switch {
	case errors.Is(err, database.ErrNotFound) || err == nil && it.Standing() == stored.GoneUnsent:
		done()
		return it, false
	case err != nil:
		f.log.Warn("read the item of an operation", "ino", op.Ino, "err", err)
		f.queue.requeue(op)
		return it, false
	}
	return it, true
}
