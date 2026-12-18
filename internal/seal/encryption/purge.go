package encryption

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func KindChanged(up stored.Item, sealedNow bool) bool {
	return up.RExists && sealedNow != (up.SealSize > 0)
}

var errNoHead = errors.New("Drive tells no revisions of the file: its old revisions stay for now")

func (p *Policy) PurgeLater(id, head string) {
	p.listMu.Lock()
	defer p.listMu.Unlock()
	lines := lines(p.store, statekeys.SealPurge)
	if line := id + " " + head; !slices.Contains(lines, line) {
		if err := p.store.SetState(statekeys.SealPurge, strings.Join(append(lines, line), "\n")); err != nil {
			p.log.Warn("keep the revisions to delete of a sealed file", "id", id, "err", err)
		}
	}
}

func (p *Policy) Purge(ctx context.Context, drive drive) {
	p.listMu.Lock()
	todo := lines(p.store, statekeys.SealPurge)
	p.listMu.Unlock()
	for _, line := range todo {
		p.purgeLine(ctx, drive, line)
	}
}

func (p *Policy) purgeLine(ctx context.Context, drive drive, line string) {
	id, head, _ := strings.Cut(line, " ")
	t, err := p.queue.Acquire(ctx, false, actionqueue.Purge, actionqueue.Subtree(id))
	if err != nil {
		return
	}
	defer t.Done()
	p.listMu.Lock()
	listed := slices.Contains(lines(p.store, statekeys.SealPurge), line)
	p.listMu.Unlock()
	if !listed {
		return
	}
	if err := purgeFile(ctx, drive, p.log, id, head); err != nil {
		p.log.Warn("delete the old revisions of a file sealed or opened", "id", id, "err", err)
		return
	}
	p.listMu.Lock()
	defer p.listMu.Unlock()
	left := slices.DeleteFunc(lines(p.store, statekeys.SealPurge), func(l string) bool { return l == line })
	if err := p.store.SetState(statekeys.SealPurge, strings.Join(left, "\n")); err != nil {
		p.log.Warn("keep the revisions to delete of sealed files", "err", err)
	}
}

func purgeFile(ctx context.Context, drive drive, log *slog.Logger, id, head string) error {
	revs, listErr := drive.Revisions(ctx, id)
	rf, err := drive.Get(ctx, id)
	switch {
	case errors.Is(err, driveerrors.ErrNotFound):

		return nil
	case err != nil:
		return err
	case rf.HeadRevision == "":

		return errNoHead
	case errors.Is(listErr, driveerrors.ErrNotFound):
		return nil
	case listErr != nil:
		return listErr
	}
	n := 0
	for _, rev := range revs {
		if rev == head || rev == rf.HeadRevision {
			continue
		}
		if err := drive.DeleteRevision(ctx, id, rev); err != nil {
			return err
		}
		n++
	}
	log.Info("deleted the old revisions of a file sealed or opened", "id", id, "count", n)
	return nil
}
