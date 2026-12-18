package linkedfolders

import (
	"testing"
	"time"
)

func TestTheCopiesArePassedEveryTenSecondsUnlessSet(t *testing.T) {
	t.Parallel()
	if got := (Options{}).copyEvery(); got != 10*time.Second {
		t.Errorf("the copies are passed every %v by default, want 10s", got)
	}
	if got := (Options{CopyEvery: time.Second}).copyEvery(); got != time.Second {
		t.Errorf("the pass set to 1s goes every %v", got)
	}
}
