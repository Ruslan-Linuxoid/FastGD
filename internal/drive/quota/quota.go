package quota

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"log/slog"
)

type Limits struct {
	MaxChildren, MaxDepth int
	DailyUpload           int64
	FreeUnits, FreeBytes  int64
}

type Quota struct {
	store *database.Store
	clock clock.Clock
	log   *slog.Logger
	lim   Limits

	noLogin atomic.Bool

	told *refusals

	last       atomic.Pointer[driveapi.Quota]
	quotaStale atomic.Bool

	refused atomic.Pointer[string]

	lastReadOnlyReason atomic.Pointer[string]

	upMu  sync.Mutex
	upSum int64
	upAt  time.Time

	usage usageCounts

	dirtyOverWarnedAt time.Time

	limitWarnedAt atomic.Int64

	dl downloadRefusals

	stateMu sync.Mutex
}

func New(store *database.Store, c clock.Clock, lim Limits, log *slog.Logger) *Quota {
	return &Quota{store: store, clock: c, lim: lim, log: log, told: newRefusals()}
}

func (q *Quota) Stale() bool { return q.quotaStale.Load() }

func (q *Quota) SetStale(stale bool) { q.quotaStale.Store(stale) }
