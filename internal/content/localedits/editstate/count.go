package editstate

import (
	"errors"
	"maps"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (m *Keeper) Count(st *State, it stored.Item) {
	m.countHere(st, it.Trashed || it.LocalOnly())
}

func (m *Keeper) countHere(st *State, here bool) {
	want := int64(0)
	if st.Dirty && !st.Released && !here {
		want = st.Size
	}
	m.waiting.Add(want - st.counted)
	st.counted = want
}

func (m *Keeper) Recount() {
	m.smu.Lock()
	states := maps.Clone(m.states)
	m.smu.Unlock()

	held := make([]*State, 0, len(states))
	inos := make([]stored.Ino, 0, len(states))
	for _, st := range states {
		if !st.Mu.TryLock() {
			st.stale.Store(true)
			continue
		}
		held = append(held, st)
		inos = append(inos, st.Ino)
	}
	here, err := m.opt.Store.StayingHere(inos)
	if err != nil {

		m.opt.Log.Warn("count the bytes that wait for Drive", "files", len(held), "err", err)
	}
	for _, st := range held {
		if err != nil {
			st.stale.Store(true)
		} else {
			stays, known := here[st.Ino]

			m.countHere(st, stays || !known)
		}
		st.Mu.Unlock()
	}
}

func (m *Keeper) Recounted(ino stored.Ino) {
	if st := m.StateIf(ino); st != nil {
		m.recount(st)
	}
}

func (m *Keeper) recount(st *State) {
	if !st.Mu.TryLock() {
		st.stale.Store(true)
		return
	}
	defer st.Mu.Unlock()
	m.recounted(st)
}

func (m *Keeper) recounted(st *State) {
	it, err := m.opt.Store.ByIno(st.Ino)
	switch {
	case errors.Is(err, database.ErrNotFound):

		it = stored.Item{Trashed: true}
	case err != nil:

		m.opt.Log.Warn("count the bytes that wait for Drive", "ino", st.Ino, "err", err)
		st.stale.Store(true)
		return
	}
	m.Count(st, it)
}

func (m *Keeper) Forget(ino stored.Ino, st *State) {
	st.Mu.Lock()
	defer st.Unlock()
	if st.Dirty || st.Writers > 0 {
		return
	}
	m.smu.Lock()
	defer m.smu.Unlock()
	if m.states[ino] == st {
		delete(m.states, ino)
		st.Released = true
	}
}

func (m *Keeper) ForgetContent(ino stored.Ino, id string) error {
	st := m.StateIf(ino)
	if st == nil || !st.Mu.TryLock() {
		if st != nil {
			st.dropped.Store(true)
		}
		m.Gone(ino, nil)
	} else {
		m.Gone(ino, st)
		st.Unlock()
	}
	return m.opt.Disk.Remove(ino, id)
}

func (m *Keeper) Gone(ino stored.Ino, st *State) {
	m.smu.Lock()
	if st == nil || m.states[ino] == st {
		delete(m.states, ino)
	}
	delete(m.notTakenUp, ino)
	m.smu.Unlock()
	m.opt.Work.Forget(ino)
	if st != nil {
		st.Released = true
		m.Count(st, stored.Item{})
	}
}
