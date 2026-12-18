package clock_test

import (
	"runtime"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
)

func start() time.Time { return time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC) }

func fired(c <-chan time.Time) (time.Time, bool) {
	select {
	case at := <-c:
		return at, true
	default:
		return time.Time{}, false
	}
}

func TestATimerFiresOnceTheClockPassesItsTime(t *testing.T) {
	c := clock.NewFake(start())
	tm := c.NewTimer(time.Minute)
	c.Advance(59 * time.Second)
	if _, ok := fired(tm.C()); ok {
		t.Fatal("the timer fired before its time")
	}
	c.Advance(time.Hour)
	at, ok := fired(tm.C())
	if !ok || !at.Equal(start().Add(time.Minute)) {
		t.Fatalf("fired %v at %v, want at its time", ok, at)
	}
	if c.Waiting() != 0 {
		t.Fatal("a fired timer stays on the clock")
	}
}

func TestAStoppedTimerDoesNotFire(t *testing.T) {
	c := clock.NewFake(start())
	tm := c.NewTimer(time.Second)
	if !tm.Stop() {
		t.Fatal("stop of a waiting timer reports it was not waiting")
	}
	c.Advance(time.Minute)
	if _, ok := fired(tm.C()); ok {
		t.Fatal("a stopped timer fired")
	}
}

func TestATickerTicksAtEachPeriodAndDropsMissedTicks(t *testing.T) {
	c := clock.NewFake(start())
	tk := c.NewTicker(time.Second)
	c.Advance(3 * time.Second)
	at, ok := fired(tk.C())
	if !ok || !at.Equal(start().Add(time.Second)) {
		t.Fatalf("first tick %v at %v", ok, at)
	}
	if _, ok := fired(tk.C()); ok {
		t.Fatal("missed ticks are kept")
	}
	c.Advance(time.Second)
	if at, _ := fired(tk.C()); !at.Equal(start().Add(4 * time.Second)) {
		t.Fatalf("tick at %v, want 4 s on", at)
	}
	tk.Stop()
	c.Advance(time.Minute)
	if _, ok := fired(tk.C()); ok {
		t.Fatal("a stopped ticker ticked")
	}
}

func TestEachTimerFiresAtItsOwnTimeAndAfterFuncRuns(t *testing.T) {
	c := clock.NewFake(start())
	ran := make(chan time.Time, 1)
	c.AfterFunc(2*time.Second, func() { ran <- c.Now() })
	late := c.NewTimer(3 * time.Second)
	early := c.NewTimer(time.Second)
	c.Advance(5 * time.Second)
	for _, w := range []struct {
		tm clock.Timer
		at time.Duration
	}{{early, time.Second}, {late, 3 * time.Second}} {
		if at, _ := fired(w.tm.C()); !at.Equal(start().Add(w.at)) {
			t.Fatalf("a timer of %v fired at %v", w.at, at)
		}
	}
	<-ran
	if !c.Now().Equal(start().Add(5 * time.Second)) {
		t.Fatalf("the clock stands at %v", c.Now())
	}
}

func TestSleepReturnsOnceTheClockMovesOn(t *testing.T) {
	c := clock.NewFake(start())
	done := make(chan struct{})
	go func() {
		c.Sleep(time.Minute)
		close(done)
	}()
	for c.Waiting() == 0 {
		runtime.Gosched()
	}
	select {
	case <-done:
		t.Fatal("sleep returned before the clock moved")
	default:
	}
	c.Advance(time.Minute)
	<-done
}
