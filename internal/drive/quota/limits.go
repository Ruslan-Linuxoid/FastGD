package quota

import (
	"errors"
	"fmt"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const uploadedRecount = time.Minute

func (q *Quota) Room(it stored.Item, old, size, dirtyNow int64) error {
	added := size - old
	if it.LocalOnly() || added <= 0 {

		return nil
	}
	if size > MaxFileSize {

		return syscall.EFBIG
	}
	if why := q.refused.Load(); why != nil {
		q.readOnly(it, *why)
		return syscall.EROFS
	}
	dirty := dirtyNow + added
	if left := q.lim.DailyUpload - q.uploadedToday(); dirty > left {
		q.readOnly(it, "the dirty files would not fit what the daily upload limit leaves", "dirty", dirty, "left", left)
		return syscall.EROFS
	}
	if last := q.last.Load(); last != nil && last.Limit > 0 && dirty > last.Limit-last.Usage {
		q.readOnly(it, "the dirty files would not fit the free space in Drive", "dirty", dirty, "free", last.Limit-last.Usage)
		return syscall.EROFS
	}
	return nil
}

func (q *Quota) readOnly(it stored.Item, why string, args ...any) {
	if switched(&q.lastReadOnlyReason, why) {
		q.log.Warn("the mount takes no more content until Drive can take it",
			append([]any{"id", it.ID, "why", why}, args...)...)
	}
}

func (q *Quota) uploadedToday() int64 {
	q.upMu.Lock()
	defer q.upMu.Unlock()
	now := q.clock.Now()
	if now.Sub(q.upAt) >= uploadedRecount {
		n, err := uploadedSince(q.store, now.Add(-QuotaWindow))
		if err != nil {
			q.log.Warn("count the bytes uploaded today", "err", err)
			return q.upSum
		}
		q.upSum, q.upAt = n, now
	}
	return q.upSum
}

func (q *Quota) CountUpload(size int64) {
	now := q.clock.Now()
	if err := recordUpload(q.store, now, size, now.Add(-QuotaWindow)); err != nil {
		q.log.Warn("count an upload", "err", err)
	}
	q.upMu.Lock()
	defer q.upMu.Unlock()
	q.upSum += size
}

func (q *Quota) Refuse(why string) {
	q.stateMu.Lock()
	defer q.stateMu.Unlock()
	if switched(&q.refused, why) {
		q.log.Error("Drive takes no more uploads; writes of content get EROFS until an upload goes through", "why", why)
		if err := q.store.SetState(statekeys.UploadsRefused, why); err != nil {
			q.log.Warn("keep the refusal of uploads", "err", err)
		}
	}
}

func (q *Quota) LiftIdleRefusal() {
	if q.refused.Load() == nil {
		return
	}
	q.log.Info("nothing is left to upload, so nothing tells whether Drive takes uploads: writes are let through")
	q.accepted()
}

func (q *Quota) accepted() {
	if q.refused.Load() == nil {
		return
	}
	q.stateMu.Lock()
	defer q.stateMu.Unlock()
	if q.refused.Swap(nil) != nil {
		q.log.Info("Drive takes uploads again")
		q.lastReadOnlyReason.Store(nil)
		if err := q.store.DeleteState(statekeys.UploadsRefused); err != nil {
			q.log.Warn("drop the refusal of uploads", "err", err)
		}
	}
}

func (q *Quota) SignedOut(err error) {
	if !errors.Is(err, driveerrors.ErrLoginExpired) {
		return
	}
	q.stateMu.Lock()
	defer q.stateMu.Unlock()
	if q.noLogin.Swap(true) {
		return
	}
	q.log.Error("Drive does not take the sign-in: changes made here wait, and nothing is undone, until the account "+
		"signs in again", "err", err)
	if err := q.store.SetState(statekeys.LoginNeeded, strconv.FormatInt(q.clock.Now().UnixNano(), 10)); err != nil {
		q.log.Warn("keep the need to sign in", "err", err)
	}
}

func (q *Quota) SignedIn() bool {
	if !q.noLogin.Load() {
		return false
	}
	q.stateMu.Lock()
	defer q.stateMu.Unlock()
	if !q.noLogin.Swap(false) {
		return false
	}
	q.log.Info("Drive takes the sign-in again")
	if err := q.store.DeleteState(statekeys.LoginNeeded); err != nil {
		q.log.Warn("drop the need to sign in", "err", err)
	}
	return true
}

func (q *Quota) AcceptedBytes(size int64) {
	if size > 0 {
		q.accepted()
	}
}

func (q *Quota) LoadRefusal() error {
	_, ok, err := q.store.GetState(statekeys.LoginNeeded)
	if err != nil {
		return fmt.Errorf("read the need to sign in kept by the last run: %w", err)
	}
	if ok {
		q.noLogin.Store(true)
	}
	why, ok, err := q.store.GetState(statekeys.UploadsRefused)
	if err != nil {
		return fmt.Errorf("read the refusal of uploads kept by the last run: %w", err)
	}
	if ok {
		q.refused.Store(&why)
	}
	return nil
}

func (q *Quota) RoomIn(parent stored.Item, levels int) (failed string, err error) {
	maxChildren, maxDepth := q.lim.MaxChildren, q.lim.MaxDepth

	n := 0
	if !drivekinds.IsVirtual(parent.Parent) {
		if n, err = filetree.New(q.store).ChildCount(parent.ID, maxChildren); err != nil {
			return "count the items of a folder", err
		}
	}
	if n >= maxChildren {
		q.WarnRefused(Refusal{ID: parent.ID, Right: "items"}, "a Drive folder holds no more items",
			"folder", parent.ID, "items", n, "limit", maxChildren)
		return "", syscall.ENOSPC
	}
	if levels == 0 {
		return "", nil
	}
	depth, err := filetree.New(q.store).Depth(parent.ID, maxDepth)
	if err != nil {
		return "depth of a folder", err
	}
	if depth+levels > maxDepth {
		q.WarnRefused(Refusal{ID: parent.ID, Right: "depth"}, "Drive keeps folders no deeper",
			"folder", parent.ID, "depth", depth+levels, "limit", maxDepth)
		return "", syscall.ENOSPC
	}
	return "", nil
}

func (q *Quota) Levels(it stored.Item) (int, error) {
	if it.Kind != drivekinds.KindDir {
		return 0, nil
	}
	height, err := filetree.New(q.store).Height(it.ID, q.lim.MaxDepth)
	if err != nil {
		return 0, err
	}
	return 1 + height, nil
}

const dirtyOverEvery = 10 * time.Minute

func (q *Quota) WarnDirtyOver(over, limit int64) {
	now := q.clock.Now()
	switch {
	case over <= 0:
		q.dirtyOverWarnedAt = time.Time{}
	case q.dirtyOverWarnedAt.IsZero() || now.Sub(q.dirtyOverWarnedAt) >= dirtyOverEvery:
		q.log.Warn("the dirty files take more than the cache limit until they are uploaded", "over", over, "limit", limit)
		q.dirtyOverWarnedAt = now
	}
}

func switched(p *atomic.Pointer[string], v string) bool {
	last := p.Swap(&v)
	return last == nil || *last != v
}
