package quota

import (
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func TestUsageCountsByTheMinuteAndForgetsOldMinutes(t *testing.T) {
	t.Parallel()
	_, s, _ := stand(t)
	t0 := time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)
	addUsagesOfThreeMinutes(t, s, t0)
	if units, bytes, err := UsageSince(s.Read(), t0); err != nil || units != 305 || bytes != 4196 {
		t.Fatalf("since the start: %d units and %d bytes, %v", units, bytes, err)
	}
	if units, bytes, err := UsageSince(s.Read(), t0.Add(time.Minute)); err != nil || units != 100 || bytes != 0 {
		t.Fatalf("since a minute later: %d units and %d bytes, %v", units, bytes, err)
	}

	later := t0.Add(24*time.Hour + time.Minute)
	if err := addUsage(s, later, 5, 0, later.Add(-24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if units, _, err := UsageSince(s.Read(), t0.Add(-time.Hour)); err != nil || units != 105 {
		t.Fatalf("after the day moved on: %d units, %v", units, err)
	}
}

func addUsagesOfThreeMinutes(t *testing.T, s *database.Store, t0 time.Time) {
	t.Helper()
	for _, u := range []struct {
		at           time.Time
		units, bytes int64
	}{{t0, 5, 100}, {t0.Add(30 * time.Second), 200, 4096}, {t0.Add(2 * time.Minute), 100, 0}} {
		if err := addUsage(s, u.at, u.units, u.bytes, u.at.Add(-24*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
}
