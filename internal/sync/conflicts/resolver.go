package conflicts

import (
	"context"
	"log/slog"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

type Resolver struct {
	*settler

	Undo *reverter

	seals *encryption.Seals
}

type settler struct {
	*unused

	clock clock.Clock
	drive Drive
	lost  *lostfound.Shelf

	fault func(step string) error
}

type reverter struct {
	*settler

	r *Resolver
}

type Drive interface {
	Get(ctx context.Context, id string) (*driveapi.File, error)
}

type Options struct {
	Store *database.Store
	Cache *contentcache.Cache

	Local *localcontent.Content
	Edits *localedits.Files
	Shown *kernelview.View

	Opened interface{ Opened(ino stored.Ino) bool }
	Log    *slog.Logger
	Clock  clock.Clock
	Drive  Drive
	Seals  *encryption.Seals

	Queue *actionqueue.Queue
}

func New(o Options, fault func(step string) error) *Resolver {
	s := &settler{
		unused: &unused{store: o.Store, cache: o.Cache, local: o.Local, edits: o.Edits, shown: o.Shown, opened: o.Opened,
			queue: o.Queue, log: o.Log},
		clock: o.Clock, drive: o.Drive, fault: fault,
		lost: lostfound.New(lostfound.Options{Store: o.Store, Local: o.Local, Edits: o.Edits, Shown: o.Shown,
			Queue: o.Queue, Log: o.Log, Clock: o.Clock}, fault),
	}
	r := &Resolver{settler: s, seals: o.Seals}
	r.Undo = &reverter{settler: s, r: r}
	return r
}

func (c *Resolver) Lost() *lostfound.Shelf { return c.lost }
