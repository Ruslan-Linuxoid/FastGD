package upload

import (
	"testing"
	"time"
)

func TestUploadLimitWaitsUpToAnHour(t *testing.T) {
	t.Parallel()
	for n := 1; n < 20; n++ {
		if d := limitBackoff(n); d < 48*time.Second || d > time.Hour {
			t.Fatalf("attempt %d waits %v", n, d)
		}
	}
	if d := limitBackoff(15); d < 48*time.Minute {
		t.Fatalf("a long refused upload waits %v, want about an hour", d)
	}
	requireLimitBackoffDoubles(t)
}

func longestLimitBackoff(n int) (d time.Duration) {
	for range 200 {
		d = max(d, limitBackoff(n))
	}
	return d
}

func requireLimitBackoffDoubles(t *testing.T) {
	t.Helper()

	if d := longestLimitBackoff(1); d < 66*time.Second || d > 72*time.Second {
		t.Fatalf("the first refused upload waits up to %v, want a minute and its spread", d)
	}
	for n := 1; n < 6; n++ {
		if a, b := longestLimitBackoff(n), longestLimitBackoff(n+1); b < a*19/10 || b > a*21/10 {
			t.Fatalf("attempt %d waits up to %v and attempt %d up to %v, want twice as long", n, a, n+1, b)
		}
	}
}
