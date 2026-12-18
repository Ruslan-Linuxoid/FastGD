package cacheroom

import (
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type toldLimits struct {
	mu   sync.Mutex
	took []int64
	fail bool
}

func (l *toldLimits) CacheLimitChanged(limit int64, _ string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.took = append(l.took, limit)
	if l.fail {
		return errors.New("the disk is full")
	}
	return nil
}

type roomy struct{}

func (roomy) Free() (int64, error)        { return 1 << 40, nil }
func (roomy) DirtyIDs() ([]string, error) { return nil, nil }

func (roomy) CachedPieces() ([]stored.CachedPiece, error) { return nil, nil }
func (roomy) Path(id string) string                       { return id }
func (roomy) Held() int64                                 { return 0 }

func limitCache(t *testing.T, told *toldLimits) *Room {
	t.Helper()
	c, err := Open(Options{Dir: t.TempDir(), Size: 1 << 30, Disk: roomy{}, Records: roomy{}, Tell: told,
		Log: slog.New(slog.DiscardHandler), Clock: clock.NewFake(time.Unix(0, 0))}, 0)
	if err != nil {
		t.Fatal(err)
	}
	c.takeLimit(1000000, 0, "cache_size")
	told.took = nil
	return c
}

func TestALimitIsToldWhenItMovesByAHundredth(t *testing.T) {
	t.Parallel()
	told := &toldLimits{}
	c := limitCache(t, told)
	c.takeLimit(1005000, 0, "cache_size")
	if len(told.took) != 0 {
		t.Fatalf("a limit that moved by less than a hundredth was told: %v", told.took)
	}
	c.takeLimit(1020000, 0, "cache_size")
	if len(told.took) != 1 || told.took[0] != 1020000 {
		t.Fatalf("a limit that moved by two hundredths with the same cause was told as %v", told.took)
	}
}

func TestALimitNotTakenIsToldAgain(t *testing.T) {
	t.Parallel()
	told := &toldLimits{}
	c := limitCache(t, told)
	told.fail = true
	c.takeLimit(1020000, 0, "cache_size")
	told.fail = false
	c.takeLimit(1020000, 0, "cache_size")
	c.takeLimit(1020000, 0, "cache_size")
	if len(told.took) != 2 {
		t.Fatalf("the limit went to Tell %d times, want twice: once failed, once taken", len(told.took))
	}
}
