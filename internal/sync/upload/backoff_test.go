package upload

import (
	"testing"
	"time"
)

func TestTheFirstWaitAfterAFailureIsFiveSecondsUnlessSet(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		least, from, to time.Duration
		n               int
	}{
		{0, 5 * time.Second, 6 * time.Second, 1},
		{0, 10 * time.Second, 12 * time.Second, 2},
		{500 * time.Millisecond, 500 * time.Millisecond, 600 * time.Millisecond, 1},
		{500 * time.Millisecond, time.Second, 1200 * time.Millisecond, 2},
	} {
		if got := backoff(c.n, c.least); got < c.from || got > c.to {
			t.Errorf("the wait after %d failures with the least %v is %v, want %v to %v", c.n, c.least, got, c.from,
				c.to)
		}
	}
}
