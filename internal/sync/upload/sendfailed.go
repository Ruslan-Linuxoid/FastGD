package upload

import (
	"context"
	"errors"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type sendFailure struct {
	op      Op
	it      stored.Item
	err     error
	unsent  bool
	kind    opKind
	started time.Time
}

type answers struct {
	login, denied, busy, refused, again bool
}

func (f *Uploads) failed(ctx context.Context, fl sendFailure, done func()) {
	a := f.answersTo(fl)
	if f.undoTry(ctx, fl, a) {
		done()
		return
	}
	attempts := fl.op.Attempts + 1
	next := f.nextTry(fl, a, attempts)
	if serr := f.rows.failOp(fl.op, attempts, next, fl.err.Error(), failureOf(fl.err, a)); serr != nil {
		f.log.Error("save upload failure", "id", fl.it.ID, "err", serr)
	}

	if f.damageAlarm(fl.it, fl.err) || a.login {
		return
	}
	f.log.Warn("upload failed", "id", fl.it.ID, "name", fl.it.Name, "attempt", attempts, "retry_at", next, "err", fl.err)
}

func (f *Uploads) answersTo(fl sendFailure) answers {
	login := driveerrors.IsLoginExpired(fl.err)
	denied := !fl.unsent && deniedBy(fl.err, fl.kind)
	a := answers{
		login:   login,
		denied:  denied,
		busy:    driveerrors.IsBusy(fl.err),
		refused: !fl.unsent && !login && !denied && driveerrors.IsRefusal(fl.err),
	}
	if !fl.unsent && fl.kind == sendsUpdate && driveerrors.IsPrecondition(fl.err) {

		a.refused = false
		if a.again = f.retries.goesAgain(fl.op.ID); !a.again {
			a.busy = true
		}
	}
	return a
}

func deniedBy(err error, kind opKind) bool {
	return driveerrors.IsDenied(err) || kind == sendsUpdate && driveerrors.IsConflict(err)
}

func (f *Uploads) undoTry(ctx context.Context, fl sendFailure, a answers) bool {

	asks := fl.it
	fresh, nerr := f.store.ByIno(fl.op.Ino)
	if nerr == nil {
		asks = fresh
	}
	tries := f.undoTries(fl.op, asks, a)
	if tries > 0 && nerr != nil {

		f.log.Warn("read an item before undoing a change Drive does not take: nothing is undone now", "id", fl.it.ID, "err",
			nerr)
		return false
	}
	if tries == 0 {
		return false
	}
	waiting, rerr := f.rows.successors(fl.op.ID)
	if rerr == nil {
		rerr = f.conflicts.Undo.Revert(ctx, fl.op.Ino, waiting, tries, fl.err)
	}
	if rerr != nil && ctx.Err() == nil {
		f.log.Error("undo a change Drive does not take", "id", fl.it.ID, "name", fl.it.Name, "err", rerr)
	}
	return rerr == nil
}

func (f *Uploads) undoTries(op Op, asks stored.Item, a answers) int {
	switch {
	case a.again:
	case a.denied:
		return 1
	case a.refused && op.refusedWith(asks) >= refusedTries:
		return refusedTries
	case a.busy:

		if n := f.retries.answered(op.ID, op.busyWith(asks) == 1); n > busyRetries {
			return n
		} else if op.busyWith(asks) >= answersMax {
			return answersMax
		}
	}
	return 0
}

func (f *Uploads) nextTry(fl sendFailure, a answers, attempts int) time.Time {
	now := f.clock.Now()
	next := now.Add(backoff(attempts, f.leastBackoff))
	switch {
	case a.again:
		next = now
	case a.busy:
		next = f.retries.waitFor(fl.kind, fl.started, now)
	case a.login:
		f.limits.SignedOut(fl.err)
	case errors.Is(fl.err, driveerrors.ErrUploadLimit):
		f.limits.Refuse("Drive answered that the daily upload limit is reached")
		next = now.Add(limitBackoff(attempts))
	case errors.Is(fl.err, driveerrors.ErrStorageFull):
		f.limits.Refuse("Drive answered that its storage is full")
	}

	if asked := now.Add(driveerrors.WaitAsked(fl.err)); asked.After(next) {
		next = asked
	}
	return next
}

func failureOf(err error, a answers) failure {
	switch {
	case a.busy:
		return failedBusy
	case a.refused:
		return failedRefused
	case a.login, driveerrors.IsNetwork(err):

		return failedOffline
	}
	return failed
}

func (f *Uploads) damageAlarm(it stored.Item, err error) bool {
	if !errors.Is(err, localedits.ErrMD5) {
		if st := f.edits.Keeper.StateIf(it.Ino); st != nil {

			st.Sound()
		}
		return false
	}
	fails := f.edits.Keeper.State(it).Damaged()
	if fails < md5Alarm {
		return false
	}
	f.log.Error("upload keeps arriving damaged", "id", it.ID, "name", it.Name, "in_a_row", fails)
	return true
}
