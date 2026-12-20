package reseal

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

const (
	walkFresh = 15 * time.Minute
	walkRenew = 5 * time.Minute

	claimPolls = 2
)

type Seals interface {
	Marked() []string
	Switching() []string
	SealedBy(it stored.Item) string
	Sends(it stored.Item) bool
	Keyed() bool
}

type Walks struct {
	store *database.Store
	drive *driveapi.Client
	queue *actionqueue.Queue
	clock clock.Clock
	log   *slog.Logger

	claimWait time.Duration

	claimSpread time.Duration
	mu          sync.Mutex

	written map[string]time.Time

	claims map[string]claim

	scanned time.Time
}

func NewWalks(store *database.Store, drive *driveapi.Client, queue *actionqueue.Queue, clk clock.Clock,
	log *slog.Logger, poll time.Duration,
) *Walks {
	return &Walks{store: store, drive: drive, queue: queue, clock: clk, log: log, claimWait: claimPolls * poll,
		claimSpread: poll,
		written:     map[string]time.Time{}, claims: map[string]claim{}}
}

func parseWalk(v string) (string, time.Time, bool) {
	machine, at, ok := strings.Cut(v, " ")
	sec, err := strconv.ParseInt(at, 10, 64)
	if !ok || err != nil || machine == "" {
		return "", time.Time{}, false
	}
	return machine, time.Unix(sec, 0), true
}

func (w *Walks) OthersWalk(ctx context.Context, folder string) bool {
	return folder != "" && w.othersFresh(ctx, folder)
}

func (w *Walks) Renew(ctx context.Context, ids []string) {
	now := w.clock.Now()
	for _, id := range ids {
		w.mu.Lock()
		due := now.Sub(w.written[id]) >= walkRenew
		w.mu.Unlock()
		if !due {
			continue
		}
		if mark, ok := w.mark(now); ok && w.write(ctx, id, mark) {
			w.mu.Lock()
			w.written[id] = now
			w.mu.Unlock()
		}
	}
}

func (w *Walks) Done(ctx context.Context, walked, left []string) {
	for _, id := range walked {
		if slices.Contains(left, id) {
			continue
		}
		w.mu.Lock()
		_, marked := w.written[id]
		delete(w.written, id)
		w.mu.Unlock()
		if marked {
			w.write(ctx, id, "")
		}
	}
}

func (w *Walks) ClaimLeft(ctx context.Context, seals Seals, take func(ctx context.Context, id string) error) {
	if !seals.Keyed() {
		return
	}
	now := w.clock.Now()
	w.mu.Lock()
	scan := w.scanned.IsZero() || now.Sub(w.scanned) >= walkRenew
	if scan {
		w.scanned = now
	}
	w.mu.Unlock()
	if scan {
		w.startClaims(seals, now)
	}
	w.mu.Lock()
	ids := slices.Sorted(maps.Keys(w.claims))
	w.mu.Unlock()
	for _, id := range ids {
		w.claimStep(ctx, id, now, take)
	}
}

func (w *Walks) othersFresh(ctx context.Context, id string) bool {
	v, err := w.drive.SealWalk(ctx, id)
	if err != nil {
		return false
	}
	m, at, ok := parseWalk(v)
	if !ok {
		return false
	}

	mine, known := w.machine()
	return !known || m != mine && w.clock.Now().Sub(at) < walkFresh
}

func (w *Walks) write(ctx context.Context, id, v string) bool {
	chain, err := filetree.Chain(w.store, id)
	if err != nil {
		w.log.Warn("read the folders above a folder marked to seal", "id", id, "err", err)
		return false
	}
	t, err := w.queue.Acquire(ctx, false, actionqueue.SealMark, actionqueue.Subtree(chain...))
	if err != nil {
		return false
	}
	defer t.Done()
	if _, err := w.drive.UpdateMeta(ctx, id, driveapi.MetaUpdate{SealWalk: &v}); err != nil {
		w.log.Warn("write the mark of a walk of a folder marked to seal", "id", id, "err", err)
		return false
	}
	return true
}

func (w *Walks) mark(now time.Time) (string, bool) {
	m, ok := w.machine()
	return m + " " + strconv.FormatInt(now.Unix(), 10), ok
}

func (w *Walks) machine() (string, bool) {
	m, err := machine(w.store)
	if err != nil {
		w.log.Warn("read the id of this machine", "err", err)
		return "", false
	}
	return m, true
}

func (w *Walks) startClaims(seals Seals, now time.Time) {
	switching := seals.Switching()
	sends := func(it stored.Item) int {
		if seals.Sends(it) {
			return 1
		}
		return 0
	}
	none := func(string, error) int { return 0 }
	for _, id := range seals.Marked() {
		it, err := w.store.ByID(id)
		if err != nil || slices.Contains(switching, id) || Walk(w.store, it, sends, none) == 0 {
			continue
		}
		mine, known := w.machine()
		if !known {
			return
		}
		w.mu.Lock()
		if _, on := w.claims[id]; !on {
			w.claims[id] = claim{at: now.Add(spread(mine, id, w.claimSpread))}
		}
		w.mu.Unlock()
	}
}

type claim struct {
	mine string
	at   time.Time
}

func (w *Walks) claimStep(ctx context.Context, id string, now time.Time,
	take func(ctx context.Context, id string) error,
) {
	w.mu.Lock()
	cl := w.claims[id]
	w.mu.Unlock()
	if now.Before(cl.at) {
		return
	}
	if cl.mine == "" {
		mine, known := w.mark(now)
		if !known || w.othersFresh(ctx, id) || !w.write(ctx, id, mine) {
			w.forget(id)
			return
		}
		w.mu.Lock()
		w.claims[id] = claim{mine: mine, at: now.Add(w.claimWait)}
		w.mu.Unlock()
		return
	}
	w.forget(id)
	if v, err := w.drive.SealWalk(ctx, id); err != nil || v != cl.mine {
		return
	}
	w.mu.Lock()
	w.written[id] = now
	w.mu.Unlock()
	if err := take(ctx, id); err != nil {
		w.log.Warn("take up the walk of a folder marked to seal", "id", id, "err", err)
	}
}

func (w *Walks) forget(id string) {
	w.mu.Lock()
	delete(w.claims, id)
	w.mu.Unlock()
}
