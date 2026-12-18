package clock

import "time"

type Scaled struct {
	At time.Time
	K  int
}

func (s Scaled) Now() time.Time { return s.At.Add(time.Since(s.At) * time.Duration(s.K)) }

func (s Scaled) Since(t time.Time) time.Duration { return s.Now().Sub(t) }

func (s Scaled) Until(t time.Time) time.Duration { return t.Sub(s.Now()) }

func (s Scaled) After(d time.Duration) <-chan time.Time { return time.After(s.wall(d)) }

func (s Scaled) Sleep(d time.Duration) { time.Sleep(s.wall(d)) }

func (s Scaled) NewTimer(d time.Duration) Timer {
	return scaledTimer{realTimer{time.NewTimer(s.wall(d))}, s}
}

func (s Scaled) AfterFunc(d time.Duration, f func()) Timer {
	return scaledTimer{realTimer{time.AfterFunc(s.wall(d), f)}, s}
}

func (s Scaled) NewTicker(d time.Duration) Ticker {
	return scaledTicker{realTicker{time.NewTicker(s.wall(d))}, s}
}

func (s Scaled) wall(d time.Duration) time.Duration {
	if d <= 0 {
		return d
	}
	return max(d/time.Duration(s.K), 1)
}

type scaledTimer struct {
	realTimer

	s Scaled
}

func (t scaledTimer) Reset(d time.Duration) bool { return t.t.Reset(t.s.wall(d)) }

type scaledTicker struct {
	realTicker

	s Scaled
}

func (k scaledTicker) Reset(d time.Duration) { k.t.Reset(k.s.wall(d)) }
