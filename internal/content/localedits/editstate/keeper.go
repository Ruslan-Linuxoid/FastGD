package editstate

import (
	"log/slog"
	"maps"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/workcopy"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type Upload struct {
	Item stored.Item

	Gen  int64
	Size int64

	Remote stored.Remote

	SentMD5 string

	SentHash uint64

	SentMeta stored.Sent

	Same bool
}

type records interface {
	Store

	StayingHere(inos []stored.Ino) (map[stored.Ino]bool, error)
}

type Options struct {
	Store records

	Disk interface {
		Remove(ino stored.Ino, id string) error
	}

	Work *workcopy.Copies
	Log  *slog.Logger
}

type Keeper struct {
	opt Options

	smu    sync.Mutex
	states map[stored.Ino]*State

	notTakenUp map[stored.Ino]bool

	waiting atomic.Int64

	found atomic.Pointer[func(*State)] `testhook:"OnFound"`
}

func New(o Options) *Keeper {
	return &Keeper{opt: o, states: map[stored.Ino]*State{}, notTakenUp: map[stored.Ino]bool{}}
}

func (m *Keeper) Bytes() int64 { return m.waiting.Load() }

func (m *Keeper) State(it stored.Item) *State {
	m.smu.Lock()
	defer m.smu.Unlock()
	st := m.states[it.Ino]
	if st == nil {
		st = &State{of: m, Ino: it.Ino, Gen: it.Gen, Dirty: it.Dirty, Size: it.Size, Mtime: it.Mtime,
			Basing: make(chan struct{}, 1)}
		st.Show()
		m.states[it.Ino] = st
	}
	return st
}

func (m *Keeper) StateIf(ino stored.Ino) *State {
	m.smu.Lock()
	st := m.states[ino]
	m.smu.Unlock()
	if st != nil {
		m.tellFound(st)
	}
	return st
}

func (m *Keeper) Lock(it stored.Item) *State {
	for {
		st := m.State(it)
		m.tellFound(st)
		st.Mu.Lock()
		if !st.Released {
			return st
		}
		st.Unlock()
	}
}

func (m *Keeper) All() map[stored.Ino]*State {
	m.smu.Lock()
	defer m.smu.Unlock()
	return maps.Clone(m.states)
}

func (m *Keeper) NotTakenUp(ino stored.Ino) bool {
	m.smu.Lock()
	defer m.smu.Unlock()
	return m.notTakenUp[ino]
}

func (m *Keeper) SetNotTakenUp(ino stored.Ino, waits bool) {
	m.smu.Lock()
	defer m.smu.Unlock()
	if waits {
		m.notTakenUp[ino] = true
	} else {
		delete(m.notTakenUp, ino)
	}
}

func (m *Keeper) Busy(now time.Time, emptyIdle time.Duration) []stored.Ino {
	m.smu.Lock()
	states := maps.Clone(m.states)
	m.smu.Unlock()
	var out []stored.Ino
	for ino, st := range states {
		if !st.Mu.TryLock() {
			out = append(out, ino)
			continue
		}
		if st.LastWrite.After(now) {

			st.LastWrite = now
		}
		if st.Writers > 0 && (st.Unflushed || st.Size == 0 && now.Sub(st.LastWrite) < emptyIdle) {
			out = append(out, ino)
		}
		st.Unlock()
	}
	return out
}

func (m *Keeper) tellFound(st *State) {
	if found := m.found.Load(); found != nil {
		(*found)(st)
	}
}
