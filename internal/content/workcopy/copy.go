package workcopy

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type Clean interface {
	cleanBytes

	Path(id string) string
	Dir() string

	HandOver(ino stored.Ino, id string, base int64, t *actionqueue.Ticket) (*actionqueue.Ticket, error)

	MarkEdited(ino stored.Ino) error

	LowDisk() bool

	Touched(ino stored.Ino)
	Changed()

	WindowCap() int64
}

type cleanBytes interface {
	Generation(ino stored.Ino) (uint64, error)

	Fetch(ctx context.Context, f contentcache.File, ranges [][2]int64) error

	Check(ctx context.Context, f contentcache.File) error
}

type Writer interface {
	OpenWrite(id string) (*os.File, error)
}

type Source interface {
	Download(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error
	Revision(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error
}

type Drive interface {
	Get(ctx context.Context, id string) (*driveapi.File, error)
}

type syncer interface {
	Sync(f *os.File) error
}

type programSync struct{}

func (programSync) Sync(f *os.File) error { return diskio.Sync(f, diskio.Program) }

type Store interface {
	InTx(what string, change func(tx database.Tx) error) error

	ByIno(ino stored.Ino) (stored.Item, error)
}

type Copies struct {
	clean  Clean
	local  Writer
	store  Store
	source Source
	drive  Drive

	mu     sync.Mutex
	copies map[stored.Ino]*working

	syncFile syncer
}

type working struct {
	pages sync.Mutex

	base int64
	tail bool

	ready chan struct{}
}

func New(clean Clean, local Writer, store Store, source Source, drive Drive) *Copies {
	return &Copies{clean: clean, local: local, store: store, source: source, drive: drive,
		copies: map[stored.Ino]*working{}, syncFile: programSync{}}
}

func (m *Copies) SameBase(ctx context.Context, id, md5 string) error {
	rf, err := m.drive.Get(ctx, id)
	if err != nil {
		return err
	}
	if rf.MD5 != md5 {
		return fmt.Errorf("%w: based on md5 %s, Drive has %s", ErrBaseGone, md5, rf.MD5)
	}
	return nil
}

func (m *Copies) Forget(ino stored.Ino) {
	m.mu.Lock()
	delete(m.copies, ino)
	m.mu.Unlock()
}

func (m *Copies) MakeLocal(
	ino stored.Ino, id string, base int64, t *actionqueue.Ticket,
) (tail bool, held *actionqueue.Ticket, err error) {
	w := m.working(ino)
	ready := make(chan struct{})
	w.pages.Lock()
	w.ready = ready
	w.pages.Unlock()
	defer func() {
		w.pages.Lock()
		w.ready = nil
		if err == nil {
			w.base, w.tail = base, tail
		}
		w.pages.Unlock()
		close(ready)
	}()
	fw, err := m.clean.HandOver(ino, id, base, t)
	if err != nil {
		fw.Done()
		return false, nil, err
	}
	fd, err := os.Open(m.clean.Path(id))
	if err != nil {
		fw.Done()
		return false, nil, err
	}
	defer fd.Close()
	if tail, err = tailMissing(fd, base); err != nil {
		fw.Done()
		return false, nil, fmt.Errorf("%s: %w", id, err)
	}
	return tail, fw, nil
}

func (m *Copies) ResumeLocal(ino stored.Ino, base int64, tail bool) error {
	if err := m.clean.MarkEdited(ino); err != nil {
		return err
	}
	w := m.working(ino)
	w.pages.Lock()
	w.base, w.tail = base, tail
	w.pages.Unlock()
	return nil
}

func (m *Copies) working(ino stored.Ino) *working {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.copies[ino]
	if w == nil {
		w = &working{}
		m.copies[ino] = w
	}
	return w
}

type Local struct {
	Ino stored.Ino
	ID  string

	BaseGone bool

	Rev string

	SameBase bool

	MD5 string
}

var ErrBaseGone = errors.New("the file changed in Drive " +
	"before the parts of its version not cached were fetched")

func (m *Copies) openLocal(ctx context.Context, l Local) (*working, *os.File, error) {
	w := m.working(l.Ino)
	w.pages.Lock()
	ready := w.ready
	w.pages.Unlock()
	if ready != nil {
		select {
		case <-ready:
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
	fd, err := m.local.OpenWrite(l.ID)
	if errors.Is(err, fs.ErrNotExist) {

		if it, ierr := m.store.ByIno(l.Ino); ierr == nil && it.ID != l.ID {
			fd, err = m.local.OpenWrite(it.ID)
		}
	}
	if err != nil {
		return nil, nil, err
	}
	return w, fd, nil
}
