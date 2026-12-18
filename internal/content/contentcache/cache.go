package contentcache

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/cacheroom"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

const prefetchWorkers = 4

const joinAbove = 128

const readTries = 3

var errClosed = errors.New("closed")

var ErrStale = errors.New("the file changed in Drive since it was opened")

var errSwitched = errors.New("version replaced during the read")

var errReplaced = errors.New("the sparse file was deleted or replaced during the download")

type Source func(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error

type Downloader interface {
	Download(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error
}

type File struct {
	Ino  stored.Ino
	ID   string
	Size int64

	Base int64

	MD5 string

	Rev string

	Gen uint64
}

type Cache struct {
	opt Options
	log *slog.Logger

	mu     sync.Mutex
	closed bool

	gens map[stored.Ino]*gen

	q *actionqueue.Queue

	room *cacheroom.Room

	dl *downloads
	ev *evictions
	ck *checks
}

func (c *Cache) Room() *cacheroom.Room { return c.room }

func (c *Cache) DirtyOver() int64 {
	c.ev.refresh(false)
	return c.room.DirtyOver()
}

func (c *Cache) SetDriveFiles(n int64) {
	c.room.SetDriveFiles(n)
	c.ev.refresh(true)
}

func (c *Cache) RoomFor(n int64) bool { return c.room.RoomFor(n, c.Held()) }

func (c *Cache) Held() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	var open int64
	for _, g := range c.gens {
		if g.refs == 0 || g.local || g.stale {
			continue
		}
		open += g.roomOf()
		for _, fl := range g.inflight {
			open += fl.reserved.Load()
		}
	}
	return open
}

func (c *Cache) Close() {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	c.dl.stopBg()
	c.dl.wg.Wait()
	_ = c.q.Stop(c.dl.bg)
}

func (e *evictions) refresh(force bool) {
	if e.c.room.Refresh(force) && e.c.room.Over(e.c.Held()) > 0 {
		e.c.room.TrimSoon()
	}
}

func (c *Cache) path(id string) string { return PathIn(c.opt.Dir, id) }

func PathIn(dir, id string) string { return cacheroom.PathIn(dir, id) }

func (c *Cache) act(outer bool, k actionqueue.Kind, inos ...stored.Ino) *actionqueue.Ticket {
	var objs [2]actionqueue.Object
	for i, ino := range inos {
		objs[i] = actionqueue.File(uint64(ino))
	}
	t, _ := c.q.Acquire(c.dl.bg, outer, k, objs[:len(inos)]...)
	return t
}

func (d *downloads) isCurrent(g *gen, ino stored.Ino) bool {
	d.c.mu.Lock()
	defer d.c.mu.Unlock()
	return d.c.gens[ino] == g
}

func (d *downloads) isStale(g *gen) bool {
	d.c.mu.Lock()
	defer d.c.mu.Unlock()
	return g.stale
}

func (d *downloads) isLocal(g *gen) bool {
	d.c.mu.Lock()
	defer d.c.mu.Unlock()
	return g.local
}
