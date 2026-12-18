package quota

import (
	"fmt"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
)

const Interval = 5 * time.Minute

const ProbeInterval = 5 * time.Second

const unknownFree = 1 << 50

func (q *Quota) Keep(now driveapi.Quota) error {
	q.last.Store(&now)
	return q.store.SetState(statekeys.Quota, fmt.Sprintf("%d %d %d", now.Limit, now.Usage, now.Files()))
}

func (q *Quota) Load() (files int64, known bool, err error) {
	limit, usage, files, known, ok, err := keptQuota(q.store)
	if err != nil {
		return 0, false, fmt.Errorf("read the quota kept by the last run: %w", err)
	}
	if !ok {
		return 0, false, nil
	}
	q.last.Store(&driveapi.Quota{Limit: limit, Usage: usage})
	return files, known, nil
}

func (q *Quota) StatFs() (total, free int64) {
	last := q.last.Load()
	if last == nil || last.Limit == 0 {
		var used int64
		if last != nil {
			used = last.Usage
		}
		return used + unknownFree, unknownFree
	}
	return last.Limit, max(0, last.Limit-last.Usage)
}
