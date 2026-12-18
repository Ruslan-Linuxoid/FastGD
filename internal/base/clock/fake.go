package clock

import (
	"sort"
	"sync"
	"time"
)

type Fake struct {
	mu  sync.Mutex
	now time.Time

	armed []*fakeTimer
}

func NewFake(start time.Time) *Fake { return &Fake{now: start} }

func (f *Fake) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *Fake) Since(t time.Time) time.Duration { return f.Now().Sub(t) }

func (f *Fake) Until(t time.Time) time.Duration { return t.Sub(f.Now()) }

func (f *Fake) After(d time.Duration) <-chan time.Time { return f.NewTimer(d).C() }

func (f *Fake) Sleep(d time.Duration) { <-f.After(d) }

func (f *Fake) NewTimer(d time.Duration) Timer {
	return f.arm(&fakeTimer{f: f, c: make(chan time.Time, 1)}, d)
}

func (f *Fake) AfterFunc(d time.Duration, fn func()) Timer {
	return f.arm(&fakeTimer{f: f, fn: fn}, d)
}

func (f *Fake) NewTicker(d time.Duration) Ticker {
	if d <= 0 {
		panic("clock: a ticker of no period")
	}
	return fakeTicker{f.arm(&fakeTimer{f: f, c: make(chan time.Time, 1), every: d}, d)}
}

func (f *Fake) Waiting() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.armed)
}

func (f *Fake) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	end := f.now.Add(d)
	for {
		t := f.nextLocked(end)
		if t == nil {
			break
		}
		f.now = t.at
		t.fireLocked()
	}
	f.now = end
}

func (f *Fake) nextLocked(end time.Time) *fakeTimer {
	sort.SliceStable(f.armed, func(i, j int) bool { return f.armed[i].at.Before(f.armed[j].at) })
	if len(f.armed) == 0 || f.armed[0].at.After(end) {
		return nil
	}
	return f.armed[0]
}

func (f *Fake) arm(t *fakeTimer, d time.Duration) *fakeTimer {
	f.mu.Lock()
	defer f.mu.Unlock()
	t.at = f.now.Add(d)
	f.armed = append(f.armed, t)
	if d <= 0 {
		t.fireLocked()
	}
	return t
}

func (f *Fake) unarmLocked(t *fakeTimer) bool {
	for i, a := range f.armed {
		if a == t {
			f.armed = append(f.armed[:i], f.armed[i+1:]...)
			return true
		}
	}
	return false
}

type fakeTimer struct {
	f     *Fake
	at    time.Time
	c     chan time.Time
	fn    func() `testhook:"Fake NewFake"`
	every time.Duration
}

func (t *fakeTimer) C() <-chan time.Time { return t.c }

func (t *fakeTimer) Stop() bool {
	t.f.mu.Lock()
	defer t.f.mu.Unlock()
	return t.f.unarmLocked(t)
}

func (t *fakeTimer) Reset(d time.Duration) bool {
	t.f.mu.Lock()
	was := t.f.unarmLocked(t)
	if t.every > 0 {
		t.every = d
	}
	t.f.mu.Unlock()
	t.f.arm(t, d)
	return was
}

func (t *fakeTimer) fireLocked() {
	if t.every > 0 {
		t.at = t.at.Add(t.every)
	} else {
		t.f.unarmLocked(t)
	}
	if t.fn != nil {
		go t.fn()
		return
	}
	select {
	case t.c <- t.f.now:
	default:
	}
}

type fakeTicker struct{ t *fakeTimer }

func (k fakeTicker) C() <-chan time.Time   { return k.t.c }
func (k fakeTicker) Stop()                 { k.t.Stop() }
func (k fakeTicker) Reset(d time.Duration) { k.t.Reset(d) }
