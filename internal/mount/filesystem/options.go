package filesystem

import (
	"cmp"
	"log/slog"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/cacheroom"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/quota"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type Options struct {
	CacheDir string
	Drive    *driveapi.Client

	Seal  encryption.Access
	Clock clock.Clock

	HoleUnit int64

	FieldsMark string

	UID, GID uint32

	Log *slog.Logger

	CacheSize     int64
	TransferTime  time.Duration
	PrefetchShare float64

	Limits quota.Limits

	Room room

	FileMode, DirMode uint32

	Tune tune

	ReadOnly bool

	Fault func(step string) error

	Queue *actionqueue.Queue
}

type room struct {
	MinLimit int64

	Disk cacheroom.Disk

	MinFree int64
}

type tune struct {
	ResumableFrom int64

	PollEvery    time.Duration
	LeastBackoff time.Duration
	ResealSpread time.Duration
}

func (o *Options) defaults() {
	o.FieldsMark = cmp.Or(o.FieldsMark, driveapi.FieldsMark())
	o.Clock = cmp.Or[clock.Clock](o.Clock, clock.Real{})
	o.Log = cmp.Or(o.Log, slog.New(slog.DiscardHandler))
	o.FileMode, o.DirMode = cmp.Or(o.FileMode, 0o600), cmp.Or(o.DirMode, 0o700)
	o.Limits.MaxChildren = positive(o.Limits.MaxChildren, quota.MaxChildren)
	o.Limits.MaxDepth = positive(o.Limits.MaxDepth, drivekinds.MaxDepth)
	o.Limits.DailyUpload = positive(o.Limits.DailyUpload, quota.DailyUpload)
	o.Limits.FreeUnits = positive(o.Limits.FreeUnits, quota.FreeUnitsPerDay)
	o.Limits.FreeBytes = positive(o.Limits.FreeBytes, quota.FreeBytesPerDay)
}

func positive[T int | int64](v, drives T) T {
	if v > 0 {
		return v
	}
	return drives
}
