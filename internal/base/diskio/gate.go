package diskio

import (
	"os"
	"sync"

	"golang.org/x/sys/unix"
)

type gate struct {
	n int

	mu   sync.Mutex
	used int

	waiting map[Who][]*sync.Mutex

	syncs map[file]*syncs
}

func newGate(n int) *gate {
	return &gate{n: n, waiting: map[Who][]*sync.Mutex{}, syncs: map[file]*syncs{}}
}

func (g *gate) run(who Who, do func() error) error {
	g.take(who)
	defer g.give()
	return do()
}

func (g *gate) take(who Who) {
	g.mu.Lock()
	if g.fits(who) {
		g.used++
		g.mu.Unlock()
		return
	}
	w := locked()
	g.waiting[who] = append(g.waiting[who], w)
	g.mu.Unlock()
	w.Lock()
}

func locked() *sync.Mutex {
	m := new(sync.Mutex)
	m.Lock()
	return m
}

func (g *gate) fits(who Who) bool {
	if who == Program {
		return g.used < g.n
	}
	return g.used < g.n-1 && len(g.waiting[Program]) == 0
}

func (g *gate) give() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.used--
	for _, who := range []Who{Program, Background} {
		for len(g.waiting[who]) > 0 && g.used < g.limit(who) {
			g.waiting[who][0].Unlock()
			g.waiting[who] = g.waiting[who][1:]
			g.used++
		}
	}
}

func (g *gate) limit(who Who) int {
	if who == Program {
		return g.n
	}
	return g.n - 1
}

type file struct {
	dev, ino uint64
	data     bool
}

type syncs struct {
	running *round
	next    *round
}

type round struct {
	led bool
	who Who

	done *sync.Mutex
	err  error

	joined int
}

func (r *round) wait() {
	r.done.Lock()
	r.done.Unlock()
}

func (g *gate) sync(f *os.File, data bool, who Who, do func() error) error {
	var st unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &st); err != nil {
		return &os.PathError{Op: "fstat", Path: f.Name(), Err: err}
	}

	return g.syncFile(file{dev: uint64(st.Dev), ino: st.Ino, data: data}, who, do)
}

func (g *gate) syncFile(k file, who Who, do func() error) error {
	g.mu.Lock()
	s := g.syncs[k]
	if s == nil {
		s = &syncs{}
		g.syncs[k] = s
	}
	if s.next == nil {
		s.next = &round{done: locked()}
	}
	r := s.next
	r.joined++
	if who == Program {
		r.who = Program
	}
	if r.led {
		g.mu.Unlock()
		r.wait()
		return r.err
	}
	r.led = true
	for s.running != nil {

		c := s.running
		g.mu.Unlock()
		c.wait()
		g.mu.Lock()
	}
	s.running = r
	lead := r.who
	g.mu.Unlock()
	g.take(lead)

	g.mu.Lock()
	s.next = nil
	g.mu.Unlock()
	r.err = do()
	g.give()
	g.mu.Lock()
	r.done.Unlock()
	s.running = nil
	if s.next == nil {
		delete(g.syncs, k)
	}
	g.mu.Unlock()
	return r.err
}
