package drivechanges

import (
	"context"
	"errors"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/reseal"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func (f *Changes) ResealSwitched(ctx context.Context) {
	ids := f.seals.Switching()
	if len(ids) == 0 || !f.seals.Ready() {
		return
	}
	f.walks.Renew(ctx, ids)
	objs := []actionqueue.Object{actionqueue.ResealList}
	for _, id := range ids {
		chain, err := filetree.Chain(f.store, id)
		if err != nil {

			f.log.Warn("read the folders above a folder whose files go to Drive anew", "id", id, "err", err)
			return
		}
		objs = append(objs, actionqueue.Subtree(chain...))
	}
	t, err := f.queue.Acquire(ctx, false, actionqueue.Reseal, objs...)
	if err != nil {
		return
	}

	ids = f.seals.Switching()
	left, total := ids[:0:0], 0
	for _, id := range ids {
		it, err := f.store.ByID(id)
		if errors.Is(err, database.ErrNotFound) {
			continue
		}
		n := 1
		if err == nil {
			n = f.reseal(t, it, false)
		}
		if n > 0 {
			left, total = append(left, id), total+n
		}
	}
	f.seals.KeepSwitching(left, total)
	t.Done()
	f.walks.Done(ctx, ids, left)
}

func (f *Changes) reseal(t *actionqueue.Ticket, it stored.Item, fromDrive bool) int {
	return reseal.Walk(f.store, it, func(it stored.Item) int {
		switch f.seals.Resealing(it) {
		case encryption.ResealKeep:
			return 0
		case encryption.ResealSend:
			var due time.Time
			if fromDrive {
				delay, err := reseal.SendDelay(f.store, it.ID, f.resealSpread)
				if err != nil {
					f.log.Warn("put off the sealing anew of a version that came from Drive", "id", it.ID, "err", err)
					return 1
				}
				due = f.clock.Now().Add(delay)
			}
			f.resend(t, it, due)
		case encryption.ResealWaits:
		}
		return 1
	}, func(id string, err error) int {
		f.log.Warn("the files of a folder keep a seal their place does not ask", "id", id, "err", err)
		return 1
	})
}

func (f *Changes) resealApplied(ctx context.Context, applied []stored.Applied, marksRead bool) {
	if !reseal.Judged(len(f.seals.Marked()), f.seals.Ready(), marksRead) {
		return
	}
	for _, a := range applied {
		moved := a.After != nil && (a.Before == nil || a.Before.Parent != a.After.Parent)
		if moved || a.After != nil && a.After.Kind == drivekinds.KindFile {
			if !f.walks.OthersWalk(ctx, f.seals.SealedBy(*a.After)) {
				f.reseal(nil, *a.After, true)
			}
		}
	}
}

type sealsOf struct{ p *encryption.Policy }

func (s sealsOf) Marked() []string               { return s.p.Marked() }
func (s sealsOf) Switching() []string            { return s.p.Switching() }
func (s sealsOf) SealedBy(it stored.Item) string { return s.p.SealedBy(it) }

func (s sealsOf) Sends(it stored.Item) bool { return s.p.Resealing(it) == encryption.ResealSend }

func (s sealsOf) Keyed() bool {
	_, err := s.p.Key()
	return err == nil
}

func (f *Changes) SwitchSeal(ctx context.Context, id string, on bool) error {
	chain, err := filetree.Chain(f.store, id)
	if err != nil {
		return err
	}
	t, err := f.queue.Acquire(ctx, true, actionqueue.SealMark, actionqueue.ResealList, actionqueue.DriveToken,
		actionqueue.Subtree(chain...))
	if err != nil {
		return err
	}
	defer t.Done()

	return f.seals.Switch(driveapi.Promptly(ctx), f.drive, id, on)
}

func (f *Changes) resend(t *actionqueue.Ticket, it stored.Item, due time.Time) {
	if err := f.edits.Changes.MakeDirty(it, true, t, due); err != nil {
		f.log.Warn("a file keeps a seal its place does not ask", "id", it.ID, "err", err)
	}
}
