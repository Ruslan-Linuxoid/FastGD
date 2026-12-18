package filesystem

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
)

type gate struct {
	bg sync.WaitGroup

	draining atomic.Bool

	starting sync.Mutex
}

func (g *gate) open(start func(bg *sync.WaitGroup)) bool {
	g.starting.Lock()
	defer g.starting.Unlock()
	if g.draining.Load() {
		return false
	}
	start(&g.bg)
	return true
}

func (g *gate) stopping() bool { return g.draining.Load() }

func (g *gate) drain(grace time.Duration) bool {

	timeout := clock.Real{}.After(grace)
	g.draining.Store(true)
	done := make(chan struct{})
	go func() {

		g.open(func(*sync.WaitGroup) {})
		g.bg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-timeout:
		return false
	}
}
