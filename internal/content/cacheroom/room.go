package cacheroom

import (
	"cmp"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type Disk interface {
	Free() (int64, error)
}

type Teller interface {
	CacheLimitChanged(limit int64, by string) error
}

type Records interface {
	DirtyIDs() ([]string, error)
	CachedPieces() ([]stored.CachedPiece, error)
}

type Options struct {
	Dir string

	Size int64

	MinLimit int64

	Unit int64

	MinFree int64

	Disk Disk

	Tell Teller

	Clock   clock.Clock
	Log     *slog.Logger
	Records Records
}

type Room struct {
	opt  Options
	room room

	worths Worths

	evicting sync.Mutex
	evicted  time.Time
	waiting  bool

	trims chan struct{}

	lowDisk atomic.Bool

	free atomic.Int64

	dirtyMoved atomic.Bool

	driveFiles atomic.Int64
}

func Open(o Options, used int64) (*Room, error) {
	if o.Disk == nil {
		o.Disk = StatFS(o.Dir)
	}
	o.MinFree = cmp.Or(o.MinFree, minFree)
	o.Clock = cmp.Or[clock.Clock](o.Clock, clock.Real{})
	r := &Room{opt: o, trims: make(chan struct{}, 1), worths: newWorths()}
	r.driveFiles.Store(-1)
	dirty, err := r.dirtyRoom()
	if err != nil {
		return nil, err
	}
	free, err := o.Disk.Free()
	if err != nil {
		return nil, fmt.Errorf("free space: %w", err)
	}
	if avail := free + used + dirty; avail/availShare < o.MinLimit {
		return nil, fmt.Errorf("%s has %d bytes for the cache, a fifth of which, %d, is less than the least cache "+
			"of %d", o.Dir, avail, avail/availShare, o.MinLimit)
	}
	r.room.used = used
	r.free.Store(free)
	return r, nil
}
