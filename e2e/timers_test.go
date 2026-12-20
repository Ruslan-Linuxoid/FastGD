//go:build e2e

package e2e

import (
	"fmt"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	fastgd "github.com/Ruslan-Linuxoid/FastGD/internal/base/daemon"
)

const (
	pollEvery    = time.Second
	copyEvery    = time.Second
	leastBackoff = 500 * time.Millisecond
	resealSpread = 6 * time.Second
)

const speedup = 10

var fast = clock.Scaled{At: time.Now(), K: speedup}

func onFast(d time.Duration) time.Duration { return d * speedup }

func shortTimers() []string {
	return []string{fmt.Sprintf("%s=%d@%d", fastgd.ClockEnv, fast.K, fast.At.UnixNano()),
		"FASTGD_POLL_EVERY=" + pollEvery.String(), "FASTGD_COPY_EVERY=" + copyEvery.String(),
		"FASTGD_LEAST_BACKOFF=" + leastBackoff.String(), "FASTGD_RESEAL_SPREAD=" + resealSpread.String(),
	}
}

func waitPolls(t *testing.T, e *emu, n int) {
	t.Helper()
	polls := func() int {
		got := 0
		for _, r := range e.Requests() {
			if r.Path == "/drive/v3/changes" {
				got++
			}
		}
		return got
	}
	before := polls()
	waitFor(t, "more polls of changes", func() bool { return polls() >= before+n })
}

func TestADaemonPollsOnTheFastClock(t *testing.T) {
	e := startEmu(t)
	d := newDaemon(t, e)
	d.start()
	waitPolls(t, e, 1)
	start := time.Now()
	waitPolls(t, e, speedup)
	if took := time.Since(start); took > speedup*pollEvery/2 {
		t.Errorf("%d polls took %v of the wall clock, want about %v", speedup, took, pollEvery)
	}
}
