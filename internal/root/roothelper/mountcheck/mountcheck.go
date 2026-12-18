package mountcheck

import (
	"log/slog"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
)

type Place struct {
	Name     string
	Dev, Ino uint64
}

type Paths interface {
	Same(name string, dev, ino uint64) bool
}

type answer struct {
	p     Place
	moved bool
}

type Checker struct {
	mu      sync.Mutex
	looking map[Place]bool

	gaveUp map[Place]bool
	late   []Place
}

func (c *Checker) Moved(places []Place, paths Paths, within time.Duration, quit <-chan struct{},
	log *slog.Logger,
) ([]Place, bool) {
	answers := make(chan answer, len(places))
	left := make(map[Place]bool, len(places))
	c.mu.Lock()
	if c.looking == nil {
		c.looking, c.gaveUp = map[Place]bool{}, map[Place]bool{}
	}
	for _, p := range places {
		if c.looking[p] {
			log.Warn("the path of the place " + p.Name + " still does not answer: it is not looked at again")
			continue
		}
		c.looking[p], left[p] = true, true
		go func() {
			moved := !paths.Same(p.Name, p.Dev, p.Ino)
			c.mu.Lock()
			defer c.mu.Unlock()
			delete(c.looking, p)
			if !c.gaveUp[p] {
				answers <- answer{p: p, moved: moved}
				return
			}
			delete(c.gaveUp, p)
			if moved {
				c.late = append(c.late, p)
			}
		}()
	}
	c.mu.Unlock()
	moved, ok := answered(left, answers, within, quit, log)
	return c.withLate(moved, left, answers), ok
}

func (c *Checker) withLate(moved []Place, left map[Place]bool, answers <-chan answer) []Place {
	c.mu.Lock()
	defer c.mu.Unlock()
	for p := range left {
		c.gaveUp[p] = true
	}
	for {
		select {
		case a := <-answers:
			delete(c.gaveUp, a.p)
			if a.moved {
				c.late = append(c.late, a.p)
			}
		default:
			moved = append(moved, c.late...)
			c.late = nil
			return moved
		}
	}
}

func answered(left map[Place]bool, answers <-chan answer, within time.Duration, quit <-chan struct{},
	log *slog.Logger,
) ([]Place, bool) {
	var moved []Place
	timeout := clock.Real{}.NewTimer(within)
	defer timeout.Stop()
	for len(left) > 0 {
		select {
		case <-quit:
			return nil, false
		case <-timeout.C():
			for p := range left {
				log.Warn("the path of the place "+p.Name+" did not answer in time: its watch stays as it is",
					"within", within)
			}
			return moved, true
		case a := <-answers:
			delete(left, a.p)
			if a.moved {
				moved = append(moved, a.p)
			}
		}
	}
	return moved, true
}

type Stat struct{}

func (Stat) Same(name string, dev, ino uint64) bool {
	var at unix.Stat_t
	return unix.Stat(name, &at) == nil && at.Dev == dev && at.Ino == ino
}

type Bindings struct {
	mu sync.Mutex
	at map[string]int
}

func (b *Bindings) Add(target string) func() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.at == nil {
		b.at = map[string]int{}
	}
	b.at[target]++
	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.at[target]--; b.at[target] == 0 {
			delete(b.at, target)
		}
	}
}

func (b *Bindings) Has(target string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.at[target] > 0
}
