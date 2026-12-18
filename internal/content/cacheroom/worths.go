package cacheroom

import (
	"slices"
	"sync"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const evictedKept = 4096

type pieceAt struct {
	ino stored.Ino
	off int64
}

type worth struct {
	hits int64

	floor float64

	fresh bool
}

type Worths struct {
	mu sync.Mutex

	of    map[stored.Ino]map[int64]*worth
	floor float64

	gone  map[pieceAt]int64
	order []pieceAt

	local map[stored.Ino]int64
}

func (w *Worths) Evicted(ino stored.Ino, off int64, value float64) {
	at := pieceAt{ino, off}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.floor = max(w.floor, value)
	hits := int64(1)
	if known := w.of[at.ino][at.off]; known != nil {
		hits = known.hits
	}
	delete(w.of[at.ino], at.off)
	if len(w.of[at.ino]) == 0 {
		delete(w.of, at.ino)
	}
	if _, ok := w.gone[at]; !ok {
		w.order = append(w.order, at)
	}
	w.gone[at] = hits
	for len(w.order) > evictedKept {
		delete(w.gone, w.order[0])
		w.order = w.order[1:]
	}
}

func (w *Worths) Hit(ino stored.Ino, off int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	known := w.known(ino, off, 1)
	if known.fresh {
		known.fresh = false
		return
	}
	known.hits++
	known.floor = w.floor
}

func (w *Worths) Came(ino stored.Ino, off, end, reads int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	known := w.known(ino, off, 0)
	known.hits += max(reads, 1)
	known.floor, known.fresh = w.floor, reads == 0
	w.order = slices.DeleteFunc(w.order, func(at pieceAt) bool {
		if at.ino != ino || at.off < off || at.off >= end {
			return false
		}
		known.hits += w.gone[at]
		delete(w.gone, at)
		return true
	})
}

func (w *Worths) LocalHit(ino stored.Ino) {
	w.mu.Lock()
	w.local[ino]++
	w.mu.Unlock()
}

func (w *Worths) Adopted(ino stored.Ino, size int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.of, ino)
	if size > 0 {
		w.of[ino] = map[int64]*worth{0: {hits: max(w.local[ino], 1), floor: w.floor}}
	}
	delete(w.local, ino)
}

func (w *Worths) Joined(ino stored.Ino, pieces []stored.Piece) {
	w.mu.Lock()
	defer w.mu.Unlock()
	was := w.of[ino]
	now := map[int64]*worth{}
	for off, known := range was {
		i, ok := pieceHolding(pieces, off)
		if !ok {
			continue
		}
		start := pieces[i].Off
		if into := now[start]; into != nil {
			into.hits += known.hits
			into.floor = max(into.floor, known.floor)
		} else {
			now[start] = &worth{hits: known.hits, floor: known.floor}
		}
	}
	if len(now) == 0 {
		delete(w.of, ino)
		return
	}
	w.of[ino] = now
}

func (w *Worths) Forget(ino stored.Ino) {
	w.mu.Lock()
	delete(w.of, ino)
	w.mu.Unlock()
}

func (w *Worths) ForgetVersion(ino stored.Ino) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.of, ino)
	delete(w.local, ino)
	w.order = slices.DeleteFunc(w.order, func(at pieceAt) bool {
		if at.ino != ino {
			return false
		}
		delete(w.gone, at)
		return true
	})
}

func (w *Worths) valueOf(p stored.CachedPiece, unit int64) float64 {
	hits, floor := int64(1), 0.0
	if known := w.of[p.Ino][p.Off]; known != nil {
		hits, floor = known.hits, known.floor
	}
	return floor + float64(hits)/float64(max((p.Len+unit-1)/unit, 1))
}

func (w *Worths) known(ino stored.Ino, off, hits int64) *worth {
	if w.of[ino] == nil {
		w.of[ino] = map[int64]*worth{}
	}
	known := w.of[ino][off]
	if known == nil {
		known = &worth{hits: hits}
		w.of[ino][off] = known
	}
	return known
}

func pieceHolding(pieces []stored.Piece, off int64) (int, bool) {
	return slices.BinarySearchFunc(pieces, off, func(p stored.Piece, off int64) int {
		switch {
		case p.Off+p.Len <= off:
			return -1
		case p.Off > off:
			return 1
		}
		return 0
	})
}

func newWorths() Worths {
	return Worths{of: map[stored.Ino]map[int64]*worth{}, gone: map[pieceAt]int64{}, local: map[stored.Ino]int64{}}
}
