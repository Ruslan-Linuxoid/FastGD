package drivelink

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
)

func TestCallGivenBackAfterItLeftTheWindowCountsOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newPacer(Limits{Units: 1000, UnitsWindow: time.Second}, clock.Real{})
		long := p.take(100, time.Now())
		if long == nil || p.used != 100 {
			t.Fatalf("scenario not built: %d units are spent", p.used)
		}
		time.Sleep(3 * time.Second)

		if ok, _ := p.fits(10, time.Now()); !ok || p.take(10, time.Now()) == nil || p.used != 10 {
			t.Fatalf("after the window %d units are spent, want the 10 of the new call", p.used)
		}
		p.giveBack(long)
		if p.used != 10 {
			t.Fatalf("giving back a call that left the window leaves %d units spent, want 10", p.used)
		}
	})
}

func TestLimitsNotSetTakeTheDefaults(t *testing.T) {
	t.Parallel()
	p := newPacer(Limits{Units: 77}, clock.NewFake(time.Unix(0, 0)))
	if p.lim.Units != 77 || p.lim.UnitsWindow != DefaultLimits().UnitsWindow ||
		p.lim.RetryFor != DefaultLimits().RetryFor ||
		p.lim.IdleRead != DefaultLimits().IdleRead {
		t.Fatalf("limits with the units alone set are %+v", p.lim)
	}
	p = newPacer(Limits{UnitsWindow: time.Minute}, clock.NewFake(time.Unix(0, 0)))
	if p.lim.Units != DefaultLimits().Units || p.lim.UnitsWindow != time.Minute {
		t.Fatalf("limits with the window alone set are %+v", p.lim)
	}
}
