package drivelink

import (
	"math"
	"sync"
	"time"
)

const (
	perSecond      = 30
	leastPerSecond = 0.1
	rateCutEvery   = 5 * time.Second
	rateGrowEvery  = time.Minute
	rateStep       = 1
)

type callRate struct {
	top float64

	mu sync.Mutex

	per float64

	sent []time.Time

	lastRefusal time.Time
	cut         time.Time
	grown       time.Time
}

func (r *callRate) span() (time.Duration, int) {
	n := max(1, math.Ceil(r.per))
	d := time.Duration(n / r.per * float64(time.Second))
	return d + d/50, int(n)
}

func (r *callRate) grow(now time.Time) {
	from := r.lastRefusal
	if r.grown.After(from) {
		from = r.grown
	}
	for ; r.per < r.top && now.Sub(from) >= rateGrowEvery; from = from.Add(rateGrowEvery) {
		r.per = min(r.top, r.per+rateStep)
		r.grown = from.Add(rateGrowEvery)
	}
}

func (r *callRate) room(now time.Time) (bool, time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.grow(now)
	over, n := r.span()
	i := 0
	for i < len(r.sent) && now.Sub(r.sent[i]) >= over {
		i++
	}
	r.sent = r.sent[i:]
	if len(r.sent) < n {
		return true, 0
	}

	wait := r.sent[len(r.sent)-n].Add(over).Sub(now)
	if r.per < r.top {

		wait = min(wait, time.Second)
	}
	return false, wait
}

func (r *callRate) count(now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, now)
}

func (r *callRate) refused(now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if now.Sub(r.cut) >= rateCutEvery {
		r.per = max(leastPerSecond, r.per/2)
		r.cut = now
	}
	r.lastRefusal = now
}

func (p *pacer) rate(write bool) *callRate {
	if write {
		return p.writes
	}
	return p.reads
}
