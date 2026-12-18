package editstate

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type State struct {
	of  *Keeper
	Ino stored.Ino
	Mu  sync.Mutex

	stale atomic.Bool

	dropped atomic.Bool

	Gen     int64
	Dirty   bool
	Writers int

	Unflushed bool
	LastWrite time.Time
	Size      int64
	Mtime     time.Time

	MD5Fails int

	SavedGen int64

	Session bool

	Released bool

	Unrecorded *Upload

	counted int64

	Basing chan struct{}

	seen atomic.Pointer[sizeTime]
}

type sizeTime struct {
	size  int64
	mtime time.Time
	local bool
}

func (m *Keeper) Snap(it stored.Item) (st *State, gen, size int64, mtime time.Time) {
	st = m.Lock(it)
	defer st.Unlock()
	return st, st.Gen, st.Size, st.Mtime
}

func (st *State) Outdated(gen int64) bool {
	st.Mu.Lock()
	defer st.Unlock()
	return st.Gen != gen
}

func (st *State) KeepSession(gen int64, save func() error) (bool, error) {
	st.Mu.Lock()
	defer st.Unlock()
	if st.Gen != gen {
		return false, nil
	}
	if err := save(); err != nil {
		return false, err
	}
	st.Session = true
	return true, nil
}

func (st *State) Damaged() int {
	st.Mu.Lock()
	defer st.Unlock()
	st.MD5Fails++
	return st.MD5Fails
}

func (st *State) Sound() {
	st.Mu.Lock()
	defer st.Unlock()
	st.MD5Fails = 0
}

func (st *State) Pending() *Upload {
	st.Mu.Lock()
	defer st.Unlock()
	return st.Unrecorded
}

func (m *Keeper) Seen(ino stored.Ino) (size int64, mtime time.Time, ok bool) {
	st := m.StateIf(ino)
	if st == nil {
		return 0, time.Time{}, false
	}

	seen := st.seen.Load()
	return seen.size, seen.mtime, seen.local
}

func (m *Keeper) SetMtime(ino stored.Ino, mtime time.Time) error {
	if err := SaveMtime(m.opt.Store, ino, mtime); err != nil {
		return err
	}
	for {
		st := m.StateIf(ino)
		if st == nil {
			return nil
		}
		st.Mu.Lock()
		if st.Released {

			st.Unlock()
			continue
		}
		st.Mtime = mtime
		st.Show()
		st.Unlock()
		return nil
	}
}

func (st *State) Unlock() {
	if st.dropped.Load() {
		st.Released = true
		st.of.Count(st, stored.Item{})
	} else if st.stale.Swap(false) {
		st.of.recounted(st)
	}
	st.Mu.Unlock()
}

func (st *State) Show() { st.seen.Store(&sizeTime{st.Size, st.Mtime, st.Dirty}) }
