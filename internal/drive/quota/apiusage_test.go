package quota

import (
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
)

func TestCountAtTheEdgeOfTheWarningStaysNear(t *testing.T) {
	t.Parallel()
	const free = 1000
	level := 0
	for _, step := range []struct {
		n    int64
		want int
	}{
		{850, 0}, {900, 1}, {890, 1}, {910, 1}, {800, 1}, {799, 0}, {890, 0}, {900, 1}, {1001, 2}, {950, 1}, {850, 1},
	} {
		if level = usageLevelAfter(step.n, free, level); level != step.want {
			t.Fatalf("at %d of %d the level is %d, want %d", step.n, free, level, step.want)
		}
	}
}

func requireWarnings(t *testing.T, lines *logLines, wantNears, wantPassed int, when string) {
	t.Helper()
	nears := len(lines.with("nears the project's free threshold"))
	passed := len(lines.with("passed the project's free threshold"))
	if nears != wantNears || passed != wantPassed {
		t.Fatalf("%s the log warns %d times that the count nears and %d that it passed, want %d and %d",
			when, nears, passed, wantNears, wantPassed)
	}
}

func TestUsageWarnsNearAndPastTheFreeThresholdOnce(t *testing.T) {
	t.Parallel()
	const kib = 1 << 10
	s := logged(t, Limits{FreeUnits: FreeUnitsPerDay, FreeBytes: 100 * kib})
	lines := s.lines
	read := driveapi.Usage{Units: 200, Bytes: 30 * kib}
	for range 2 {
		s.q.SaveUsage(read)
	}
	requireWarnings(t, lines, 0, 0, "at 60% of the threshold")
	s.q.SaveUsage(read)
	s.q.SaveUsage(driveapi.Usage{})
	requireWarnings(t, lines, 1, 0, "at 90%")
	s.q.SaveUsage(read)
	s.q.SaveUsage(driveapi.Usage{})
	requireWarnings(t, lines, 1, 1, "at 120%")
	s.restart()
	s.q.SaveUsage(driveapi.Usage{})
	requireWarnings(t, lines, 1, 2, "after a restart past the threshold")
	s.clock.Advance(25 * time.Hour)
	s.q.SaveUsage(driveapi.Usage{})
	s.q.SaveUsage(driveapi.Usage{Units: 600, Bytes: 90 * kib})
	requireWarnings(t, lines, 2, 2, "a new climb to 90%")
}

func TestUsageWarnsOfTheUnitsToo(t *testing.T) {
	t.Parallel()
	s := logged(t, Limits{FreeUnits: 1, FreeBytes: FreeBytesPerDay})
	s.q.SaveUsage(driveapi.Usage{Units: 2})
	got := s.lines.with("passed the project's free threshold")
	if len(got) != 1 || !strings.Contains(got[0], "quota units") {
		t.Fatalf("a count past a threshold of 1 unit warns %q", got)
	}
}
