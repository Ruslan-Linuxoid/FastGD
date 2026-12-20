package drivechanges

import (
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/quota"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/reseal"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/conflicts"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/recovery"
)

type Options struct {
	Store *database.Store
	Cache *contentcache.Cache
	Edits *localedits.Files
	Seals *encryption.Policy

	Queue     *actionqueue.Queue
	Limits    *quota.Quota
	Shown     *kernelview.View
	Conflicts *conflicts.Resolver
	Trust     *recovery.Trust
	Drive     *driveapi.Client

	FieldsMark string
	Clock      clock.Clock
	Log        *slog.Logger

	PollEvery time.Duration

	ResealSpread time.Duration

	ReadOnly bool
}

const FaultPoll = "poll"

const FaultMixed = "mixed"

type Changes struct {
	store      *database.Store
	cache      *contentcache.Cache
	edits      *localedits.Files
	seals      *encryption.Policy
	limits     *quota.Quota
	shown      *kernelview.View
	conflicts  *conflicts.Resolver
	trust      *recovery.Trust
	drive      *driveapi.Client
	fieldsMark string

	pollEvery    time.Duration
	resealSpread time.Duration
	clock        clock.Clock
	log          *slog.Logger

	readOnly bool

	fault func(step string) error

	pollSaved atomic.Int64

	queue *actionqueue.Queue

	walks *reseal.Walks
}

func New(o Options, fault func(step string) error) *Changes {
	if o.Queue == nil {
		panic("drivechanges: no action queue")
	}
	c := &Changes{queue: o.Queue, store: o.Store, cache: o.Cache, edits: o.Edits, seals: o.Seals, limits: o.Limits,
		shown: o.Shown, conflicts: o.Conflicts, trust: o.Trust, drive: o.Drive, fieldsMark: o.FieldsMark,
		clock: o.Clock, log: o.Log, fault: fault, pollEvery: o.pollEvery(), resealSpread: o.ResealSpread,
		readOnly: o.ReadOnly}
	c.walks = reseal.NewWalks(o.Store, o.Drive, o.Queue, o.Clock, o.Log, c.pollEvery)
	if o.Cache != nil {
		go hearMixed(c)
	}
	return c
}
