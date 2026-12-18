package quota

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

const refusalRewrite = time.Minute

type downloadRefusals struct {
	quota atomic.Pointer[string]

	abusive atomic.Pointer[string]

	written time.Time

	mu sync.Mutex
}

func (q *Quota) NoteDownload(id string, err error) {

	q.dl.mu.Lock()
	defer q.dl.mu.Unlock()
	switch {
	case errors.Is(err, driveerrors.ErrAbusive):
		q.dl.abusive.Store(&id)
		q.log.Warn("Drive refused the content of a file it flagged as abusive, which it gives to the owner alone; opens of "+
			"it get EACCES", "id", id)
		if err := refuseAbusive(q.store, q.clock.Now(), id); err != nil {
			q.log.Warn("keep the refusal of an abusive file", "err", err)
		}
	case errors.Is(err, driveerrors.ErrDownloadQuota):
		now := q.clock.Now()
		another := switched(&q.dl.quota, id)
		if another {
			q.log.Warn("Drive refused a download by its download quota; reads of what is not cached get EIO", "id", id)
		}
		if !another && now.Sub(q.dl.written) < refusalRewrite {
			return
		}
		if err := q.store.SetState(statekeys.DownloadRefused, stamps.Of(now, id)); err != nil {
			q.log.Warn("keep the refusal of a download", "err", err)
			q.dl.written = time.Time{}
			return
		}
		q.dl.written = now
	case err == nil:
		q.cleared(&q.dl.quota, id, statekeys.DownloadRefused, "Drive lets the refused file download again")
		q.cleared(&q.dl.abusive, id, statekeys.AbuseRefused, "Drive lets the flagged file download again")
	}
}

func (q *Quota) cleared(kept *atomic.Pointer[string], id string, state statekeys.Key, msg string) {
	last := kept.Load()
	if last == nil || *last != id || !kept.CompareAndSwap(last, nil) {
		return
	}
	q.log.Info(msg, "id", id)
	if err := q.store.DeleteState(state); err != nil {
		q.log.Warn("drop the refusal of a download", "err", err)
	}
}

func (q *Quota) LoadDownloadRefusal() error {
	byQuota, ok, err := keptRefusal(q.store, statekeys.DownloadRefused)
	if err != nil {
		return fmt.Errorf("read a refusal of a download kept by the last run: %w", err)
	}
	if ok {
		q.dl.quota.Store(&byQuota)
	}
	abusive, ok, err := keptRefusal(q.store, statekeys.AbuseRefused)
	if err != nil {
		return fmt.Errorf("read a refusal of an abusive file kept by the last run: %w", err)
	}
	if ok {
		q.dl.abusive.Store(&abusive)
	}
	return nil
}
