package readcache

import (
	"slices"
	"sync"
	"sync/atomic"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const listedMax = 1024

type Listing struct {
	Writes *Writes

	mu sync.Mutex

	at      uint64
	parent  stored.Item
	entries []stored.Entry
	named   map[string]stored.Item
	byIno   map[stored.Ino]stored.Item
}

type Writes struct{ atomic.Uint64 }

func (w *Writes) Around(write func() error) error {
	if w == nil {
		return write()
	}
	w.Add(1)
	defer w.Add(1)
	return write()
}

func (l *Listing) Now() (uint64, bool) {
	if l.Writes == nil {
		return 0, false
	}
	return l.Writes.Load(), true
}

func (l *Listing) Keep(at uint64, dir *stored.Item, entries []stored.Entry) {
	if dir == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.at, l.parent, l.entries = at, *dir, entries
	l.named = make(map[string]stored.Item, len(entries))
	l.byIno = make(map[stored.Ino]stored.Item, len(entries)+1)
	l.byIno[dir.Ino] = *dir
	for _, e := range entries {
		l.named[e.Display] = e.Item
		l.byIno[e.Ino] = e.Item
	}
}

func (l *Listing) KeepOne(at uint64, it stored.Item) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fresh() && l.at == at && len(l.byIno) < len(l.named)+listedMax {
		l.byIno[it.Ino] = it
	}
}

func (l *Listing) Child(parent, name string) (it stored.Item, ok, known bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.fresh() || l.parent.ID != parent {
		return stored.Item{}, false, false
	}
	it, ok = l.named[name]
	return it, ok, true
}

func (l *Listing) Under(ino stored.Ino, name string) (dir, it stored.Item, ok, known bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.fresh() || l.parent.Ino != ino {
		return dir, it, false, false
	}
	it, ok = l.named[name]
	return l.parent, it, ok, true
}

func (l *Listing) Entries(parent string) ([]stored.Entry, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.fresh() || l.parent.ID != parent {
		return nil, false
	}
	return slices.Clone(l.entries), true
}

func (l *Listing) Item(ino stored.Ino) (stored.Item, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.fresh() {
		return stored.Item{}, false
	}
	it, ok := l.byIno[ino]
	return it, ok
}

func (l *Listing) fresh() bool {
	if l.named == nil {
		return false
	}
	if l.Writes == nil || l.Writes.Load() != l.at {
		l.named, l.byIno, l.parent, l.entries = nil, nil, stored.Item{}, nil
		return false
	}
	return true
}
