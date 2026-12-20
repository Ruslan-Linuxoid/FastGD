//go:build testhooks

package filesystem

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/saveover"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/upload"
)

func (f *FS) Store() *database.Store { return f.store.db }

func (f *FS) Rows() upload.Rows { return f.up.Rows() }

func (f *FS) Tree() filetree.Tree { return filetree.New(f.store.db) }

func (f *FS) SignedOut(err error) { f.limits.SignedOut(err) }

func (f *FS) Edits() *localedits.Files { return f.edits }

func (f *FS) CheckCache(ctx context.Context, it stored.Item) error {
	return f.cache.Check(ctx, f.edits.FileOf(it))
}

func (f *FS) RefreshQuota(ctx context.Context) error { return f.changes.RefreshQuota(ctx) }

func (f *FS) WindowCap() int64 { return f.cache.WindowCap() }

func (f *FS) SaveUsage() { f.limits.SaveUsage(f.opt.Drive.TakeUsage()) }

func (f *FS) BeforeRecord(fn func() error) { f.edits.BeforeRecord(fn) }

func (f *FS) FailSwapLooks(ino stored.Ino, n int) {
	var mu sync.Mutex
	f.edits.FailLooks(func(at stored.Ino) error {
		mu.Lock()
		defer mu.Unlock()
		if at != ino || n == 0 {
			return nil
		}
		n--
		return errSwapLook
	})
}

var errSwapLook = errors.New("the content cannot be read from the disk")

func (f *FS) SaveSizes() { f.edits.Changes.SaveSizes() }

func (f *FS) WarnDirtyOver() {
	f.limits.WarnDirtyOver(f.cache.DirtyOver(), f.cache.Room().Limit())
}

func (f *FS) ReadGone(ctx context.Context) {
	f.readGone(ctx)
	f.work.bg.Wait()
}

func (f *FS) CacheLimit() int64 { return f.cache.Room().Limit() }

func (f *FS) CacheUsed() int64 { return f.cache.Room().Used() }

func (f *FS) SeedUploadSpeed(bytesPerSecond int) {
	at := time.Unix(0, 0)
	m := f.up.Meter()
	m.Arrive(0, true, at)
	m.Arrive(bytesPerSecond, false, at.Add(time.Second))
	m.Leave(at.Add(time.Second))
}

func (f *FS) BeforeFlush(fn func(id string) error) { f.edits.BeforeFlush(fn) }

func (f *FS) GiveID(ino uint64) (string, error) {
	it, err := f.store.db.ByIno(stored.Ino(ino))
	if err != nil {
		return "", err
	}
	it, err = f.up.IDs().Give(context.Background(), it)
	return it.ID, err
}

func (f *FS) UnkeepIdle(ctx context.Context) { f.edits.Bases.UnkeepIdle(ctx) }

func (f *FS) AcceptedBytes(size int64) { f.limits.AcceptedBytes(size) }

func (f *FS) MarkChangedHere(ino uint64) error {
	it, err := f.store.db.ByIno(stored.Ino(ino))
	if err != nil {
		return err
	}
	return f.edits.Changes.MakeDirty(it, false, nil, time.Time{})
}

func (f *FS) MarkResealed(ino uint64) error {
	it, err := f.store.db.ByIno(stored.Ino(ino))
	if err != nil {
		return err
	}
	return f.edits.Changes.MakeDirty(it, true, nil, time.Time{})
}

func (f *FS) Downloading() int { return f.cache.Downloading() }

func (f *FS) FillBases(ctx context.Context) {
	var wg sync.WaitGroup
	baseFetches{bases: f.edits.Bases, conflicts: f.conflicts, log: f.log}.start(ctx, &wg)
	wg.Wait()
}

func (f *FS) ChangeShown(change func(database.Visible) error, items ...stored.Item) error {
	return f.shown.Local(change, items...)
}

func (f *FS) WaitTold() { f.shown.Wait() }

func (f *FS) FinishSwaps(ctx context.Context) { f.swaps.Finish(ctx) }

func (f *FS) AgeSwaps(n int) error {
	waits, err := saveover.Waits(f.store.db.Read())
	if err != nil {
		return err
	}
	why := map[stored.Ino]string{}
	for src := range waits {
		why[src] = "aged by a test"
	}
	for range n {
		if err := f.swaps.Tries.Tried(f.log, f.store.db, waits, why, nil); err != nil {
			return err
		}
	}
	return nil
}

func (f *FS) SyncOnce(ctx context.Context) int {
	if !f.seals.Ready() {
		_ = f.PollChanges(ctx)
	}
	f.swaps.Finish(ctx)
	var wg sync.WaitGroup
	n := f.up.StartRound(ctx, upload.EmptyIdle, &wg)
	wg.Wait()
	return n
}

func (f *FS) RoundWithoutPoll(ctx context.Context) int {
	var wg sync.WaitGroup
	n := f.up.StartRound(ctx, upload.EmptyIdle, &wg)
	wg.Wait()
	return n
}

func (f *FS) CacheLimitChanged(limit int64, by string) error {
	return f.limits.CacheLimitChanged(limit, by)
}

func (f *FS) Waiting() int { return f.opt.Queue.Waiting() }

func (f *FS) HoldPoll() (release func()) {
	t, _ := f.opt.Queue.Acquire(context.Background(), false, actionqueue.Apply, actionqueue.DriveToken)
	return t.Done
}

func LinkPage(it stored.Item) []byte { return linkPage(it) }

type Notifier interface {
	Entry(parent uint64, name string)
	Attrs(ino uint64)
	Content(ino uint64)
}

var notifiers sync.Map

func (f *FS) SetNotifier(n Notifier) {
	if _, set := notifiers.Swap(f, n); set {
		return
	}
	f.shown.Listen()
	go func() {
		for {
			t, ok := f.shown.Next()
			if !ok {
				notifiers.Delete(f)
				return
			}
			go func() {
				defer t.Done()
				to, _ := notifiers.Load(f)
				n, ok := to.(Notifier)
				if !ok {

					return
				}
				for _, note := range t.Notes {
					switch note.Kind {
					case kernelview.Entry:
						n.Entry(note.Ino, note.Name)
					case kernelview.Attrs:
						n.Attrs(note.Ino)
					case kernelview.Content:
						n.Content(note.Ino)
					}
				}
			}()
		}
	}()
}
