package drivelink

import (
	"sync"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
)

type Limits struct {
	Units       int
	UnitsWindow time.Duration

	RetryFor time.Duration

	PerSecond float64

	IdleRead time.Duration
}

const idleRead = 10 * time.Second

func DefaultLimits() Limits {

	return Limits{Units: 325_000, UnitsWindow: time.Minute, RetryFor: 15 * time.Second, IdleRead: idleRead}
}

type pacer struct {
	lim   Limits
	clock clock.Clock

	mu     sync.Mutex
	spent  []*Spend
	used   int
	budget int

	lastRefusal time.Time
	grown       time.Time
	offline     bool

	back chan struct{}

	reads, writes *callRate
}

type Spend struct {
	at    time.Time
	units int
}

const (
	growth      = 0.1
	calmWindows = 5

	cutTo = 0.8

	floorDivisor = 16

	downloadUnits = 200
)

func newPacer(lim Limits, clk clock.Clock) *pacer {
	if lim.Units == 0 {
		lim.Units = DefaultLimits().Units
	}
	if lim.UnitsWindow == 0 {
		lim.UnitsWindow = DefaultLimits().UnitsWindow
	}
	if lim.RetryFor == 0 {
		lim.RetryFor = DefaultLimits().RetryFor
	}
	if lim.IdleRead == 0 {
		lim.IdleRead = DefaultLimits().IdleRead
	}
	if lim.PerSecond == 0 {
		lim.PerSecond = perSecond
	}
	rate := func() *callRate { return &callRate{top: lim.PerSecond, per: lim.PerSecond} }
	return &pacer{lim: lim, clock: clk, budget: lim.Units, reads: rate(), writes: rate(), back: make(chan struct{}, 1)}
}

func (p *pacer) expiry() time.Duration { return p.lim.UnitsWindow + p.lim.UnitsWindow/50 }

func (p *pacer) fits(units int, now time.Time) (bool, time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.prune(now)
	if p.budget < p.lim.Units && now.Sub(p.lastRefusal) >= calmWindows*p.lim.UnitsWindow &&
		now.Sub(p.grown) >= p.lim.UnitsWindow {
		p.budget = min(p.lim.Units, p.budget+max(1, int(float64(p.budget)*growth)))
		p.grown = now
	}
	if p.used == 0 || p.used+units <= p.budget {
		return true, 0
	}
	return false, p.spent[0].at.Add(p.expiry()).Sub(now)
}

func (p *pacer) take(units int, now time.Time) *Spend {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := &Spend{now, units}
	p.spent = append(p.spent, s)
	p.used += units
	return s
}

func (p *pacer) giveBack(s *Spend) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.used -= s.units
	s.units = 0
}

func (p *pacer) prune(now time.Time) {
	i := 0
	for i < len(p.spent) && now.Sub(p.spent[i].at) >= p.expiry() {
		p.used -= p.spent[i].units

		p.spent[i].units = 0
		i++
	}
	p.spent = p.spent[i:]
}

func (p *pacer) note(v driveerrors.Verdict) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.clock.Now()
	if v == driveerrors.RateLimited {
		if now.Sub(p.lastRefusal) >= p.lim.UnitsWindow/10 {
			p.prune(now)

			cut := max(int(float64(p.used)*cutTo), p.budget/2, p.lim.Units/floorDivisor, downloadUnits)
			p.budget = min(p.budget, cut)
		}
		p.lastRefusal = now
	}
	switch {
	case v == driveerrors.Offline:
		p.offline = true
	case v.Answered() && p.offline:
		p.offline = false
		select {
		case p.back <- struct{}{}:
		default:
		}
	}
}

func (p *pacer) isOffline() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.offline
}
