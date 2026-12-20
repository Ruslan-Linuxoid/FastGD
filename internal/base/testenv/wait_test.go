package testenv

import (
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

func TestWaitUntilInABubbleCountsTheBubblesTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		start := WallNow()
		WaitUntil(t, func() bool {

			ts := syscall.NsecToTimespec(int64(100 * time.Millisecond))
			_ = syscall.Nanosleep(&ts, nil)
			return WallNow().Sub(start) > 6*time.Second
		})
	})
}
