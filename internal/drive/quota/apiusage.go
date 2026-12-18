package quota

import (
	"sync"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
)

const UsageEvery = 10 * time.Second

const usageWarnAt = 0.9

const usageCalmAt = 0.8

type usageCounts struct {
	mu sync.Mutex

	pending driveapi.Usage

	unitsLevel, bytesLevel int
}

func (q *Quota) SaveUsage(u driveapi.Usage) {
	q.usage.mu.Lock()
	defer q.usage.mu.Unlock()
	p := &q.usage.pending
	p.Units += u.Units
	p.Bytes += u.Bytes
	now := q.clock.Now()
	since := now.Add(-QuotaWindow)
	if p.Units > 0 || p.Bytes > 0 {
		if err := addUsage(q.store, now, p.Units, p.Bytes, since); err != nil {
			q.log.Warn("save the use of the quota", "err", err)
			return
		}
		*p = driveapi.Usage{}
	}
	units, bytes, err := UsageSince(q.store.Read(), since)
	if err != nil {
		q.log.Warn("read the use of the quota", "err", err)
		return
	}
	q.usage.unitsLevel = q.warnUsage("quota units", units, q.lim.FreeUnits, q.usage.unitsLevel)
	q.usage.bytesLevel = q.warnUsage("downloaded bytes", bytes, q.lim.FreeBytes, q.usage.bytesLevel)
}

func usageLevel(n, free int64) int {
	switch {
	case n > free:
		return 2
	case float64(n) >= usageWarnAt*float64(free):
		return 1
	}
	return 0
}

func usageLevelAfter(n, free int64, was int) int {
	level := usageLevel(n, free)
	if level == 0 && was == 1 && float64(n) >= usageCalmAt*float64(free) {
		return 1
	}
	return level
}

func (q *Quota) warnUsage(what string, n, free int64, was int) int {
	level := usageLevelAfter(n, free, was)
	switch {
	case level <= was:
	case level == 1:
		q.log.Warn("the count of the last 24 hours nears the project's free threshold of Google",
			"what", what, "count", n, "threshold", free)
	default:
		q.log.Warn("the count of the last 24 hours passed the project's free threshold of Google; Google plans to bill "+
			"past it",
			"what", what, "count", n, "threshold", free)
	}
	return level
}
