package kernelview

import (
	"sync"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
)

type tellings struct {
	mu    sync.Mutex
	going map[uint64]chan struct{}
	begun uint64

	none chan struct{}
}

func (t *tellings) Go(tell func()) {
	t.mu.Lock()
	if t.going == nil {
		t.going = map[uint64]chan struct{}{}
	}
	if len(t.going) == 0 {
		t.none = make(chan struct{})
	}
	t.begun++
	n, done := t.begun, make(chan struct{})
	t.going[n] = done
	t.mu.Unlock()
	go func() {
		defer t.end(n, done)
		tell()
	}()
}

func (t *tellings) Begun(within time.Duration) bool {
	t.mu.Lock()
	waits := make([]chan struct{}, 0, len(t.going))
	for _, done := range t.going {
		waits = append(waits, done)
	}
	t.mu.Unlock()
	timer := clock.Real{}.NewTimer(within)
	defer timer.Stop()
	for _, done := range waits {
		select {
		case <-done:
		case <-timer.C():
			return false
		}
	}
	return true
}

func (t *tellings) Wait() {
	t.mu.Lock()
	none := t.none
	t.mu.Unlock()
	if none != nil {
		<-none
	}
}

func (t *tellings) end(n uint64, done chan struct{}) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.going, n)
	close(done)
	if len(t.going) == 0 {
		close(t.none)
	}
}
