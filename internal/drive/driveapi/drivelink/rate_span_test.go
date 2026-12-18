package drivelink

import (
	"testing"
	"time"
)

func TestARateWithAPartOfACallKeepsThePart(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		per   float64
		calls int
		over  time.Duration
	}{
		{7.5, 8, time.Second * 16 / 15},
		{1.875, 2, time.Second * 16 / 15},
		{30, 30, time.Second},
		{0.1, 1, 10 * time.Second},
	} {
		r := &callRate{top: perSecond, per: c.per}
		over, calls := r.span()
		if want := c.over + c.over/50; calls != c.calls || over != want {
			t.Errorf("at %v a second the span is %d calls in %v, want %d in %v", c.per, calls, over, c.calls, want)
		}
	}
}
