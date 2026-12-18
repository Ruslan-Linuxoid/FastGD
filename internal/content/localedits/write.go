package localedits

import (
	"context"
	"errors"
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func (m *Bases) Local(it stored.Item) Local {
	return Local{
		Ino: it.Ino, ID: it.ID, BaseGone: it.RExists && it.RMD5 != it.MD5,
		SameBase: true, MD5: it.MD5,
	}
}

const baseTries = 3

func (m *Bases) fetchBase(ctx context.Context, it stored.Item, off, end int64) (stored.Item, error) {
	for try := 1; !it.ContentLocal(); try++ {
		now, f, err := m.settledClean(ctx, it.Ino)
		if err != nil {
			return it, err
		}
		if it = now; it.ContentLocal() {
			break
		}
		if err = m.hook(stepFetch, ""); err != nil {
			return it, err
		}
		if err = m.work.FetchKept(ctx, f, off, end); err == nil {
			return it, nil
		}
		if _, err = m.afterBaseFail(it, err, try); err != nil {
			return it, err
		}
	}
	return it, m.WithBase(ctx, it.Ino, func() error { return m.work.FillAround(ctx, m.Local(it), off, end) })
}

func (m *Bases) settledClean(ctx context.Context, ino stored.Ino) (it stored.Item, f contentcache.File, err error) {
	err = m.opt.Queue.Reading(ctx, actionqueue.File(uint64(ino)), func() error {
		if it, err = m.opt.Store.ByIno(ino); err != nil {
			return err
		}
		f = cleanFile(it)
		f.Gen, err = m.opt.Disk.Generation(ino)
		return err
	})
	return it, f, err
}

func (m *Bases) afterBaseFail(it stored.Item, err error, try int) (stored.Item, error) {
	if try >= baseTries {
		return it, err
	}
	now, ierr := m.readAnewAfter(it, err)
	if ierr != nil {
		return it, ierr
	}

	if !errors.Is(err, contentcache.ErrLocal) && !anotherVersion(err, it, now) {
		return it, err
	}
	if errors.Is(err, contentcache.ErrLocal) {
		m.keeper.Lock(now).Unlock()
		if now, ierr = m.opt.Store.ByIno(it.Ino); ierr != nil {
			return it, ierr
		}
	}
	return now, nil
}

func (m *Bases) readAnewAfter(it stored.Item, err error) (stored.Item, error) {
	now, ierr := m.opt.Store.ByIno(it.Ino)
	if ierr != nil {
		return now, ierr
	}
	stale := errors.Is(err, contentcache.ErrStale) && now.Version == it.Version && now.MD5 == it.MD5
	if !stale && !errors.Is(err, contentcache.ErrMixed) {
		return now, nil
	}
	return now, fmt.Errorf("%w: %w", ErrReadAnew, err)
}

var ErrReadAnew = errors.New("the cache holds another version of the file than the database tells")

func anotherVersion(err error, it, now stored.Item) bool {
	return errors.Is(err, contentcache.ErrStale) || errors.Is(err, contentcache.ErrMixed) || now.MD5 != it.MD5 ||
		now.Size != it.Size
}

var errAnotherBase = errors.New("the file is another version than the one fetched")

func (m *Changes) Write(ctx context.Context, it stored.Item, off int64, data []byte) error {
	end := off + int64(len(data))
	fetch := func(it stored.Item) (stored.Item, error) { return m.basis.fetchBase(ctx, it, off, end) }
	grow := func(size int64) int64 { return max(size, end) }

	_, err := m.changeOnBase(it, "write", fetch, grow, func(st *editstate.State, it stored.Item) error {
		if err := m.work.WriteLocal(context.Background(), m.basis.Local(it), data, off); err != nil {
			return err
		}
		st.Size = max(st.Size, end)
		st.Unflushed = true
		return nil
	})
	return err
}

func (m *Changes) Truncate(ctx context.Context, it stored.Item, size int64) error {

	fetch := func(it stored.Item) (stored.Item, error) {
		if it.ContentLocal() {
			return it, nil
		}
		return m.basis.fetchBase(ctx, it, size, max(size, it.Size))
	}
	it, err := m.changeOnBase(it, "cut", fetch, func(int64) int64 { return size }, func(st *editstate.State,
		it stored.Item) error {
		if err := m.work.TruncateLocal(ctx, m.basis.Local(it), size); err != nil {
			return err
		}
		st.Size = size
		st.Unflushed = false
		return nil
	})
	if err != nil {
		return err
	}
	st := m.keeper.Lock(it)
	defer st.Unlock()
	return m.persist(it.Ino, st, m.uploadDue(it.Ino))
}

func (m *Changes) changeOnBase(
	it stored.Item, what string, fetch func(stored.Item) (stored.Item, error), newSize func(int64) int64,
	change func(*editstate.State, stored.Item) error,
) (stored.Item, error) {

	defer m.opt.Queue.Lease(actionqueue.Read, actionqueue.File(uint64(it.Ino))).Release()
	for try := 1; ; try++ {
		based, err := fetch(it)
		if errors.Is(err, ErrReadAnew) {
			return it, err
		}
		if err != nil {

			return it, fmt.Errorf("fetch the Drive version under the %s: %v", what, err)
		}
		err = m.change(based, newSize, change)
		if !errors.Is(err, errAnotherBase) || try >= baseTries {
			return it, err
		}
		if it, err = m.opt.Store.ByIno(it.Ino); err != nil {
			return it, err
		}
	}
}
