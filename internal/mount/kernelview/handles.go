package kernelview

import (
	"sync"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type Handles[H any] struct {
	mu   sync.Mutex
	next uint64
	open map[uint64]handleOf[H]
}

type handleOf[H any] struct {
	ino stored.Ino
	h   *H
}

func (t *Handles[H]) Add(ino stored.Ino, h *H) uint64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.open == nil {
		t.open = map[uint64]handleOf[H]{}
	}
	t.next++
	t.open[t.next] = handleOf[H]{ino: ino, h: h}
	return t.next
}

func (t *Handles[H]) Get(fh uint64) (*H, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	x, ok := t.open[fh]
	return x.h, ok
}

func (t *Handles[H]) Remove(fh uint64) (*H, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	x, ok := t.open[fh]
	delete(t.open, fh)
	return x.h, ok
}

func (t *Handles[H]) Opened(ino stored.Ino) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, x := range t.open {
		if x.ino == ino {
			return true
		}
	}
	return false
}
