package drivechanges

import (
	"testing"
	"time"
)

func TestThePollGoesEveryTenSecondsUnlessSet(t *testing.T) {
	t.Parallel()
	if got := (Options{}).pollEvery(); got != 10*time.Second {
		t.Errorf("the poll goes every %v by default, want 10s", got)
	}
	if got := (Options{PollEvery: time.Second}).pollEvery(); got != time.Second {
		t.Errorf("the poll set to 1s goes every %v", got)
	}
}
