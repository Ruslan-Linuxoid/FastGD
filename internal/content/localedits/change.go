package localedits

import (
	"cmp"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func (m *Changes) AddWriter(it stored.Item) {
	st := m.keeper.Lock(it)
	st.Writers++
	st.LastWrite = m.opt.Clock.Now()
	st.Unlock()
}

func (m *Changes) CloseWriter(ino stored.Ino) {
	st := m.keeper.StateIf(ino)
	if st == nil {
		return
	}
	st.Mu.Lock()
	st.Writers--

	m.flushed(st)
	st.Unlock()
	m.keeper.Forget(ino, st)
}

func (m *Changes) Flushed(ino stored.Ino) {
	st := m.keeper.StateIf(ino)
	if st == nil {
		return
	}
	st.Mu.Lock()
	if st.Unflushed {
		m.flushed(st)
	}
	st.Unlock()
}

func (m *Changes) flushed(st *editstate.State) {
	st.Unflushed = false
	if st.Dirty {
		_ = m.persist(st.Ino, st, m.uploadDue(st.Ino))
	}
}

func (m *Changes) change(it stored.Item, newSize func(size int64) int64, change func(st *editstate.State,
	it stored.Item) error) error {
	based := it
	st := m.keeper.Lock(it)
	defer st.Unlock()
	defer st.Show()
	it, err := m.readLocked(it.Ino, st)
	if err != nil {
		return err
	}
	if err := m.reserveRoom(it, st, newSize); err != nil {
		return err
	}
	if !st.Dirty {
		if it, err = m.markChanged(based, it, st); err != nil {
			return err
		}
	}

	if it.ResealOnly {
		if err := editstate.EndReseal(m.opt.Store, it.Ino); err != nil {
			return err
		}
		it.ResealOnly = false
	}
	if err := m.dropSession(it, st); err != nil {
		return err
	}
	if err := change(st, it); err != nil {

		st.Gen++
		return err
	}
	m.keeper.Count(st, it)
	now := m.opt.Clock.Now()
	st.Gen++
	st.LastWrite, st.Mtime = now, DriveTime(now)
	return nil
}

func (m *Changes) makeDirty(
	it stored.Item, st *editstate.State, reseal bool, t *actionqueue.Ticket, due time.Time,
) (stored.Item, error) {
	now, err := m.opt.Store.ByIno(it.Ino)
	if err != nil {
		return it, err
	}
	st.Size = now.Size
	tail, fw, err := m.work.MakeLocal(now.Ino, now.ID, now.Size, t)
	if err != nil {
		return it, err
	}
	defer fw.Done()
	if err := editstate.MarkDirty(m.opt.Store, now.Ino, now.Size, tail, reseal, due); err != nil {
		return it, err
	}
	st.Dirty = true
	now.Dirty, now.Base, now.BaseTail, now.ResealOnly = true, now.Size, tail, reseal
	m.keeper.Count(st, now)
	m.basis.wantBase(now.Ino)
	return now, nil
}

func (m *Changes) MakeDirty(it stored.Item, reseal bool, t *actionqueue.Ticket, due time.Time) error {
	st := m.keeper.Lock(it)
	defer st.Unlock()
	now, err := m.opt.Store.ByIno(it.Ino)
	if err != nil || now.ContentLocal() {
		return err
	}
	_, err = m.makeDirty(now, st, reseal, t, due)
	st.Show()
	return err
}

func (m *Changes) persist(ino stored.Ino, st *editstate.State, uploadAfter time.Time) error {
	if err := editstate.SetLocal(m.opt.Store, ino, st.Size, st.Mtime, st.Gen, uploadAfter); err != nil {
		m.opt.Log.Error("save file state", "ino", ino, "err", err)
		return err
	}
	st.SavedGen = st.Gen
	return nil
}

func (m *Changes) Sync(it stored.Item) error {
	st := m.keeper.StateIf(it.Ino)
	if st == nil {
		return nil
	}

	st.Mu.Lock()
	dirty := st.Dirty
	st.Unflushed = false
	st.Unlock()
	if dirty {
		if err := m.flush(st, it.Ino); err != nil {
			return err
		}
	}
	st.Mu.Lock()
	defer st.Unlock()
	if !st.Dirty {

		return nil
	}
	return m.persist(it.Ino, st, m.uploadDue(it.Ino))
}

func (m *Changes) flush(st *editstate.State, ino stored.Ino) error {
	var err error
	for tried := ""; ; {
		st.Mu.Lock()
		it, ierr := m.opt.Store.ByIno(ino)
		st.Unlock()
		if ierr != nil || it.ID == tried {
			return cmp.Or(ierr, err)
		}
		if err = m.syncContent(it.ID, diskio.Program); err == nil {
			return nil
		}
		tried = it.ID
	}
}

func (m *Changes) SaveSizes() {
	for ino, st := range m.keeper.All() {
		if !st.Mu.TryLock() {
			continue
		}

		if st.Dirty && st.Gen != st.SavedGen && !st.Released {
			if it, err := m.opt.Store.ByIno(ino); err == nil {
				_ = m.persist(ino, st, it.UploadAfter)
			}
		}
		st.Unlock()
	}
}

func (m *Changes) SkipDelays() error {
	return m.opt.Store.InTx("skip delays", func(tx database.Tx) error {
		return tx.UploadsDueAt(time.Time{}, time.Time{})
	})
}
