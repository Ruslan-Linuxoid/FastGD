package contentcache

import (
	"log/slog"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/cacheroom"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type Options struct {
	Dir string

	Records Records
	Queue   *actionqueue.Queue

	Source Downloader
	Log    *slog.Logger

	HoleUnit int64

	puncher sparse.Puncher

	MinFree int64

	Size  int64
	Share float64

	TransferTime time.Duration

	Disk cacheroom.Disk

	MinLimit int64

	Clock clock.Clock

	MaxSpeed int64

	Tell cacheroom.Teller
}
