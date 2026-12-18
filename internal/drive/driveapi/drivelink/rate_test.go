package drivelink

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
)

func TestCallRateFallsOnceInFiveSecondsDownToATenth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &callRate{top: perSecond, per: perSecond}

		for range 100 {
			r.refused(time.Now())
			time.Sleep(10 * time.Millisecond)
		}
		if want := float64(perSecond) / 2; r.per != want {
			t.Fatalf("after a second of refusals the rate is %v a second, want %v", r.per, want)
		}

		for range 1600 {
			r.refused(time.Now())
			time.Sleep(10 * time.Millisecond)
		}
		if want := float64(perSecond) / 16; r.per != want {
			t.Fatalf("after 17 s of refusals the rate is %v a second, want %v", r.per, want)
		}
		for range 60 {
			r.refused(time.Now())
			time.Sleep(5 * time.Second)
		}
		if r.per != leastPerSecond {
			t.Fatalf("after five minutes of refusals the rate is %v a second, want %v", r.per, leastPerSecond)
		}

		r.refused(time.Now())
		take(r)
		start := time.Now()

		time.Sleep(6 * time.Second)
		r.refused(time.Now())
		take(r)
		if took := time.Since(start); took != 10200*time.Millisecond {
			t.Fatalf("at the lowest rate the next call went after %v, want 10.2 s", took)
		}
	})
}

func TestCallRateGrowsBackByOneAMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &callRate{top: perSecond, per: perSecond}
		r.refused(time.Now())
		time.Sleep(59 * time.Second)
		requireRateAfterTake(t, r, perSecond/2, "59 s after a refusal")

		time.Sleep(3*time.Minute + 2*time.Second)
		requireRateAfterTake(t, r, perSecond/2+4, "four minutes after a refusal")

		time.Sleep(30 * time.Second)
		r.refused(time.Now())
		cut := r.per
		time.Sleep(59 * time.Second)
		requireRateAfterTake(t, r, cut, "59 s after a refusal")
		time.Sleep(2 * time.Second)
		requireRateAfterTake(t, r, cut+1, "61 s after a refusal")

		low := &callRate{top: perSecond, per: leastPerSecond}
		low.refused(time.Now())
		time.Sleep(29 * time.Minute)
		if take(low); low.per >= perSecond {
			t.Fatalf("29 minutes after the last refusal the rate is back at %v a second", low.per)
		}
		time.Sleep(90 * time.Second)
		requireRateAfterTake(t, low, perSecond, "half an hour after the last refusal")
	})
}

func requireRateAfterTake(t *testing.T, r *callRate, want float64, when string) {
	t.Helper()
	if take(r); r.per != want {
		t.Fatalf("%s the rate is %v a second, want %v", when, r.per, want)
	}
}

func take(r *callRate) {
	for {
		ok, wait := r.room(time.Now())
		if ok {
			r.count(time.Now())
			return
		}
		time.Sleep(wait)
	}
}

func TestAReturnOfTheNetworkLeavesOneMark(t *testing.T) {
	l := New(Options{})
	marks := func() int {
		n := 0
		for {
			select {
			case <-l.Reconnects():
				n++
			default:
				return n
			}
		}
	}
	l.Note(driveerrors.Passed)
	if n := marks(); n != 0 {
		t.Fatalf("an answer with the network up left %d marks", n)
	}
	for range 2 {
		l.Note(driveerrors.Offline)
		l.Note(driveerrors.Passed)
	}
	if n := marks(); n != 1 {
		t.Fatalf("two returns of the network left %d marks, want one", n)
	}
}
