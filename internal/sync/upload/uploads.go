package upload

import (
	"log/slog"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveupload"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/linkspeed"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/quota"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/conflicts"
)

type Options struct {
	Store     *database.Store
	Cache     *contentcache.Cache
	Local     *localcontent.Content
	Edits     *localedits.Files
	Seals     *encryption.Policy
	Limits    *quota.Quota
	Shown     *kernelview.View
	Conflicts *conflicts.Resolver

	Queue *actionqueue.Queue

	Opened interface{ Opened(ino stored.Ino) bool }
	Drive  *driveapi.Client
	Clock  clock.Clock
	Log    *slog.Logger

	ResumableFrom int64
	TransferTime  time.Duration

	LeastBackoff time.Duration

	Chunk func(step string) error
}

type base struct {
	store     *database.Store
	rows      Rows
	cache     *contentcache.Cache
	local     *localcontent.Content
	edits     *localedits.Files
	seals     *encryption.Policy
	limits    *quota.Quota
	shown     *kernelview.View
	conflicts *conflicts.Resolver
	actions   *actionqueue.Queue
	handles   interface{ Opened(ino stored.Ino) bool }
	drive     *driveapi.Client

	sender *driveupload.Client
	clock  clock.Clock
	log    *slog.Logger
}

type Uploads struct {
	*base

	queue *queue

	retries retries
	tx      *transfer
	ids     *IDs

	leastBackoff time.Duration
}

type transfer struct {
	*base

	upMeter linkspeed.Meter

	o Options
}

type IDs struct {
	*base

	wanted chan struct{}
}

func New(o Options) *Uploads {
	b := &base{store: o.Store, rows: NewRows(o.Store), cache: o.Cache, local: o.Local, edits: o.Edits, seals: o.Seals,
		limits: o.Limits, shown: o.Shown, conflicts: o.Conflicts, actions: o.Queue, handles: o.Opened,
		drive: o.Drive, sender: driveupload.New(o.Drive), clock: o.Clock,
		log: o.Log}
	tx := &transfer{base: b, o: o}
	tx.upMeter.SetLimit(o.Drive.Speed().Upload)
	return &Uploads{base: b, leastBackoff: o.LeastBackoff,
		queue: &queue{store: b.rows, log: o.Log, sending: map[stored.Ino]bool{}}, tx: tx,
		ids: &IDs{base: b, wanted: make(chan struct{}, 1)}}
}

func (f *Uploads) IDs() *IDs { return f.ids }

func (f *Uploads) Rows() Rows { return f.rows }

func (f *Uploads) Meter() *linkspeed.Meter { return &f.tx.upMeter }

func (f *IDs) Wanted() <-chan struct{} { return f.wanted }
