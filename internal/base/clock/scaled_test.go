package clock_test

import (
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
)

func TestAScaledClockRunsKTimesAsFast(t *testing.T) {
	t.Parallel()
	const k = 50
	s := clock.Scaled{At: time.Now(), K: k}
	twin := clock.Scaled{At: s.At, K: k}
	start := time.Now()
	waits := []func(){
		func() { s.Sleep(time.Second) },
		func() { <-s.After(time.Second) },
		func() { <-s.NewTimer(time.Second).C() },
		func() {
			tk := s.NewTicker(time.Second)
			defer tk.Stop()
			<-tk.C()
		},
		func() {
			done := make(chan struct{})
			s.AfterFunc(time.Second, func() { close(done) })
			<-done
		},
		func() {
			tm := s.NewTimer(time.Hour)
			tm.Reset(time.Second)
			<-tm.C()
		},
	}
	for _, wait := range waits {
		wait()
	}
	if took := time.Since(start); took >= time.Duration(len(waits))*time.Second/2 {
		t.Errorf("%d waits of a second each took %v of the wall clock, want a %d-th of it", len(waits), took, k)
	}
	gone := s.Since(s.At)
	if wall := time.Since(start); gone < wall*k/2 || gone > (wall+time.Second)*k {
		t.Errorf("the clock tells %v gone over %v of the wall clock, want %d times as much", gone, wall, k)
	}
	if d := twin.Since(s.Now()); d < 0 || d > time.Second {
		t.Errorf("two clocks of one start differ by %v", d)
	}
}
