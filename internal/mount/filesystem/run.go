package filesystem

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivechanges"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/quota"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/conflicts"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/saveover"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/upload"
)

func (f *FS) Run(ctx context.Context) {

	ctx = driveapi.InBackground(ctx)
	var lines sync.WaitGroup
	lines.Go(func() { f.changes.PollDrive(ctx) })
	lines.Go(func() { f.changes.WatchQuota(ctx) })
	lines.Go(func() { f.refillIDs(ctx) })
	defer lines.Wait()
	defer f.work.bg.Wait()
	seconds := f.opt.Clock.NewTicker(time.Second)
	defer seconds.Stop()
	usage := f.opt.Clock.NewTicker(quota.UsageEvery)
	defer usage.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-seconds.C():
			f.everySecond(ctx)
		case <-usage.C():
			f.limits.SaveUsage(f.opt.Drive.TakeUsage())
			if f.ReadOnly() {
				continue
			}
			f.work.open(func(bg *sync.WaitGroup) {
				bg.Go(func() { f.edits.Bases.UnkeepIdle(ctx) })
			})
		}
	}
}

func (f *FS) refillIDs(ctx context.Context) {
	for {
		if err := f.up.IDs().Fill(ctx); drivechanges.Tells(ctx, err) {
			f.log.Warn("top up fileIds", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-f.up.IDs().Wanted():
		}
	}
}

func (f *FS) everySecond(ctx context.Context) {
	f.edits.Changes.SaveSizes()
	f.limits.WarnDirtyOver(f.cache.DirtyOver(), f.cache.Room().Limit())
	f.work.open(func(bg *sync.WaitGroup) {
		if f.ReadOnly() {
			f.readGone(ctx)
			return
		}
		f.swaps.Finish(ctx)

		f.up.StartRound(ctx, upload.EmptyIdle, bg)
		f.readGone(ctx)
		baseFetches{bases: f.edits.Bases, conflicts: f.conflicts, log: f.log}.start(ctx, bg)
	})
}

func (f *FS) ReadOnly() bool { return f.opt.ReadOnly }

const StopGrace = 120 * time.Second

func (f *FS) Drain(grace time.Duration) bool { return f.work.drain(grace) }

func (f *FS) SyncNow(ctx context.Context) (left int, err error) {
	if f.ReadOnly() {
		return 0, driveerrors.ErrReadOnly
	}
	if f.work.stopping() {
		return 0, errors.New("the daemon is stopping")
	}
	if !f.seals.Ready() {
		if err := f.PollChanges(ctx); err != nil {
			return 0, fmt.Errorf("poll Drive before the sync: %w", err)
		}
	}

	for had := -1; ; {
		f.swaps.Finish(ctx)
		if left, err = f.up.SyncNow(ctx); err != nil {
			return left, err
		}
		waits, err := saveover.Waits(f.store.db.Read())
		if err != nil || len(waits) == 0 || len(waits) == had {
			return left, err
		}
		had = len(waits)
	}
}

func (f *FS) PollChanges(ctx context.Context) error { return f.changes.PollChanges(ctx) }

type baseFetches struct {
	bases     *localedits.Bases
	conflicts *conflicts.Resolver
	log       *slog.Logger
}

func (b baseFetches) start(ctx context.Context, wg *sync.WaitGroup) {
	for _, ino := range b.bases.DueBases() {
		wg.Go(func() { b.fetch(ctx, ino) })
	}
}

func (b baseFetches) fetch(ctx context.Context, ino stored.Ino) {
	gaveUp, cause := b.bases.FetchWanted(ctx, ino)
	if !gaveUp {
		return
	}
	err := b.conflicts.Undo.BaseGivenUp(ctx, ino, cause)
	if err == nil {
		return
	}
	if ctx.Err() == nil {
		b.log.Error("move a file changed here, whose Drive version Drive does not give, into Lost and Found",
			"ino", ino, "cause", cause, "err", err)
	}
	b.bases.WantAgain(ino)
}
