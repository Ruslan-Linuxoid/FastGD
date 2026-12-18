package quota

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"strconv"
	"time"
)

const limitWarnEvery = 10 * time.Minute

func (q *Quota) CacheLimitChanged(limit int64, by string) error {
	err := q.store.SetState(statekeys.CacheLimit, strconv.FormatInt(limit, 10)+" "+by)
	if err == nil {
		q.limitWarnedAt.Store(0)
		return nil
	}
	now := q.clock.Now().UnixNano()
	if last := q.limitWarnedAt.Load(); last == 0 || time.Duration(now-last) >= limitWarnEvery {
		q.log.Warn("write the cache limit for status", "err", err)
		q.limitWarnedAt.Store(now)
	}
	return err
}
