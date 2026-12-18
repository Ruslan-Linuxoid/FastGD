package localedits

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

const swapWait = time.Second

func (m *Recorder) Swap(
	ctx context.Context, src, target stored.Item, wait bool, opened func(stored.Ino) bool,
	rows func(src, target stored.Item) error,
) (done bool, why string, err error) {
	fit, err := m.fit(ctx, &src, &target, wait)
	if (err != nil && !wait) || (err == nil && !fit) {
		return false, "", err
	}
	waitCtx, cancel := context.WithTimeout(ctx, waitFor(wait))
	defer cancel()

	tt, terr := m.take(waitCtx, target.Ino)
	if terr != nil {
		return false, "the file saved over is being uploaded", stopped(ctx, terr)
	}
	defer tt.Done()
	if err != nil {

		m.opt.Log.Warn("a file renamed over another is not swapped: its content cannot be looked at, and the other "+
			"goes to Drive's trash",
			"name", src.Name, "over", target.Name, "id", target.ID, "err", err)
		return false, "", nil
	}
	held, serr := m.take(waitCtx, src.Ino)
	if serr != nil {
		return false, again(wait, "the saved file is being uploaded"), stopped(ctx, serr)
	}
	defer held.Done()
	done, err = m.swapHeld(ctx, src.Ino, target.Ino, opened, rows)
	if done || err != nil {
		return done, "", err
	}
	return false, again(wait, "the saved file or the file saved over is in use"), nil
}

func (m *Recorder) fit(ctx context.Context, src, target *stored.Item, wait bool) (bool, error) {

	if _, err := m.takeUps.TakenUp(*src); err != nil {

		return false, nil
	}
	if !wait {

		var err error
		if *src, err = m.RecordPending(*src); err != nil {
			return false, err
		}
		if *target, err = m.RecordPending(*target); err != nil {
			return false, err
		}
	}

	whole, err := (&swapping{m: m, src: *src}).wholeHere(ctx, *src)
	if err != nil {
		return false, fmt.Errorf("look at the content of the saved file: %w", err)
	}
	return whole, nil
}

func (m *Recorder) swapHeld(
	ctx context.Context, srcIno, targetIno stored.Ino, opened func(stored.Ino) bool,
	rows func(src, target stored.Item) error,
) (bool, error) {

	src, err := m.opt.Store.ByIno(srcIno)
	if err != nil {
		return false, err
	}
	target, err := m.opt.Store.ByIno(targetIno)
	if err != nil {
		return false, err
	}
	sw := swapping{m: m, src: src, target: target}
	if whole, werr := sw.wholeHere(ctx, src); !whole || werr != nil {
		return false, werr
	}
	sw.st = m.keeper.Lock(src)
	defer sw.st.Unlock()
	sw.ts = m.keeper.Lock(target)
	defer sw.ts.Unlock()

	t, err := m.opt.Queue.Acquire(ctx, true, actionqueue.Name,
		actionqueue.File(uint64(src.Ino)), actionqueue.File(uint64(target.Ino)))
	if err != nil {
		return false, err
	}
	defer t.Done()
	return sw.locked(ctx, opened, rows)
}

type swapping struct {
	m           *Recorder
	st, ts      *editstate.State
	src, target stored.Item
}

func (sw *swapping) wholeHere(ctx context.Context, it stored.Item) (bool, error) {
	m := sw.m
	if err := m.hook(stepLook, strconv.FormatUint(uint64(it.Ino), 10)); err != nil {
		return false, err
	}
	if !it.ContentLocal() {
		return m.opt.Disk.Whole(it.Ino, it.Size)
	}
	if it.Base == 0 {
		return true, nil
	}
	lacks, err := m.work.LacksBase(ctx, m.basis.Local(it))
	return !lacks, err
}

func (sw *swapping) locked(
	ctx context.Context, opened func(stored.Ino) bool, rows func(src, target stored.Item) error,
) (bool, error) {
	m := sw.m
	var err error
	if sw.src, err = m.opt.Store.ByIno(sw.src.Ino); err != nil {
		return false, err
	}
	if sw.target, err = m.opt.Store.ByIno(sw.target.Ino); err != nil {
		return false, err
	}
	if sw.blocked(opened) {
		return false, nil
	}
	if ok, err := sw.madeLocal(); !ok {
		return false, err
	}
	ok, err := sw.dropBase(ctx)
	if !ok {
		return false, err
	}
	if recorded, err := sw.swapRows(rows); !recorded {
		return false, err
	}

	if now, ierr := m.opt.Store.ByIno(sw.src.Ino); ierr == nil {
		sw.src = now
	} else {
		m.opt.Log.Error("read the file that took the fileId of the one it was saved over: its state keeps the fileId "+
			"it had until a start",
			"id", sw.target.ID, "had", sw.src.ID, "err", ierr)
	}
	m.moved(sw.st, sw.src)
	m.keeper.Gone(sw.target.Ino, sw.ts)
	return true, nil
}

func (sw *swapping) blocked(opened func(stored.Ino) bool) bool {
	inUse := sw.ts.Writers > 0 || sw.target.ContentLocal() && opened(sw.target.Ino)
	return !sw.target.RExists || sw.st.Unrecorded != nil || sw.ts.Unrecorded != nil || inUse
}

func (sw *swapping) madeLocal() (bool, error) {
	if sw.src.ContentLocal() {
		return true, nil
	}
	m := sw.m
	if whole, err := m.opt.Disk.Whole(sw.src.Ino, sw.src.Size); err != nil || !whole {
		return false, err
	}
	now, err := m.changes.makeDirty(sw.src, sw.st, false, nil, time.Time{})
	sw.st.Show()
	if err != nil {
		return false, err
	}
	sw.src = now
	return true, nil
}

func (sw *swapping) dropBase(ctx context.Context) (bool, error) {
	m := sw.m
	if sw.src.Base <= 0 {
		return true, nil
	}
	lacks, err := m.work.LacksBase(ctx, m.basis.Local(sw.src))
	if err != nil || lacks {
		return false, err
	}
	if err := m.work.DropBase(sw.src.Ino); err != nil {
		return false, err
	}
	sw.src.Base, sw.src.BaseTail = 0, false
	return true, nil
}

func (sw *swapping) swapRows(rows func(src, target stored.Item) error) (bool, error) {
	m := sw.m
	recorded := false
	err := m.opt.Local.SwapLocal(sw.src.Ino, sw.src.ID, sw.target.Ino, sw.target.ID, func() error {
		err := rows(sw.src, sw.target)
		recorded = err == nil
		return err
	})
	if !recorded {
		return false, err
	}
	if err == nil {
		err = m.opt.Store.Swapped(sw.target.ID)
	}
	if err != nil {

		m.opt.Log.Error("move the content of a file to the fileId it took", "id", sw.target.ID, "had", sw.src.ID,
			"err", err)
	}
	return true, nil
}
