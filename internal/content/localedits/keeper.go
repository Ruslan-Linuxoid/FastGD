package localedits

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/workcopy"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type records interface {
	editstate.Store
	ByID(id string) (stored.Item, error)
	ByIno(ino stored.Ino) (stored.Item, error)
	Dirty() ([]stored.Item, error)

	StayingHere(inos []stored.Ino) (map[stored.Ino]bool, error)

	Unswapped() (map[string]string, error)
	Swapped(id string) error

	KeptRevision(id string) (string, error)
	KeptRevisions() (map[string]string, error)
	ForgetKeptRevision(id string) error
}

type marks interface {
	UploadSession(ino stored.Ino) (stored.Session, error)
	MarkCreated(ino stored.Ino, r stored.Remote, m stored.Sent) error
}

type disk interface {
	workcopy.Clean
	Adopt(ino stored.Ino, size int64) error

	Remove(ino stored.Ino, id string) error
	Invalidate(ino stored.Ino, id string) error

	Whole(ino stored.Ino, size int64) (bool, error)
}

type local interface {
	workcopy.Writer
	LocalStat(id string) (int64, time.Time, error)
	CreateLocal(id string) error

	TakeFrom(src, id string) error

	SyncLocal(id string, who diskio.Who) error
	names
}

type names interface {
	LinkLocal(ino stored.Ino, id, as string) error
	UnlinkLocal(ino stored.Ino, id string) error
	MoveLocal(id, as string, who diskio.Who) error
	SwapLocal(ino stored.Ino, id string, gone stored.Ino, as string, commit func() error) error
}

type source interface {
	contentcache.Downloader
	Revision(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error
}

type limits interface {
	Room(it stored.Item, old, size, waiting int64) error

	SetStale(stale bool)
}

type shown interface {
	Restated(inos ...stored.Ino)
}

type Options struct {
	Disk   disk
	Local  local
	Store  records
	Marks  marks
	Drive  drive
	Source source
	Clock  clock.Clock
	Log    *slog.Logger

	Queue *actionqueue.Queue

	Quota limits

	RetryAfter time.Duration

	Shown shown
}

type edits struct {
	opt Options

	takingUp sync.Mutex

	fault atomic.Pointer[func(step string) error]

	sentMu sync.Mutex
	sent   map[stored.Ino]sent
}

func Open(o Options, fault func(step string) error) *Files {
	e := &edits{opt: o, sent: map[stored.Ino]sent{}}
	if fault != nil {
		e.fault.Store(&fault)
	}
	w := workcopy.New(o.Disk, o.Local, o.Store, o.Source, o.Drive)
	k := editstate.New(editstate.Options{Store: o.Store, Disk: o.Disk, Work: w, Log: o.Log})
	b := &Bases{edits: e, bases: bases{wanted: map[stored.Ino]*baseTry{}}, keeper: k, work: w}
	c := &Changes{edits: e, keeper: k, basis: b, work: w}
	b.changes = c
	t := &takeUps{edits: e, keeper: k, work: w, basis: b}
	return &Files{edits: e, takeUps: t, Keeper: k, Bases: b, Changes: c,
		Recorder: &Recorder{edits: e, keeper: k, takeUps: t, basis: b, changes: c, work: w}}
}

func (m *Files) Flush(id string) error { return m.syncContent(id, diskio.Background) }

func (e *edits) syncContent(id string, who diskio.Who) error {
	if err := e.hook(stepFlush, id); err != nil {
		return err
	}
	return e.opt.Local.SyncLocal(id, who)
}

func (e *edits) hook(step, of string) error {
	if f := e.fault.Load(); f != nil {
		return (*f)(step + of)
	}
	return nil
}

func (m *Files) FileOf(it stored.Item) contentcache.File {
	f := cleanFile(it)
	if st := m.Keeper.StateIf(it.Ino); st != nil {
		st.Mu.Lock()

		if st.Dirty {
			f.Size = st.Size
		}
		st.Unlock()
	}
	if it.ContentLocal() {
		f.Base = 0
	}
	return f
}

func cleanFile(it stored.Item) contentcache.File {
	return contentcache.File{Ino: it.Ino, ID: it.ID, Size: it.Size, Base: it.Size, MD5: it.ContentMD5(), Rev: it.Rev}
}

func DriveTime(t time.Time) time.Time { return t.Truncate(time.Millisecond) }
