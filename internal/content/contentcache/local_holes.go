package contentcache

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

var ErrLocal = errors.New("the file is changed here")

const HeldPrefix = "held-"

func (c *Cache) HandOver(ino stored.Ino, id string, base int64, t *actionqueue.Ticket) (
	fw *actionqueue.Ticket, err error,
) {
	g, err := c.dl.current(ino)
	if err != nil {
		return nil, err
	}
	stopping, handing := c.ev.stopForHandOver(g)
	defer func() {
		if err != nil {

			c.mu.Lock()
			g.local = false
			c.mu.Unlock()
		}
		close(handing)
	}()

	for _, fl := range stopping {
		fl.waitEnd()
	}
	fw, _ = c.q.Under(c.dl.bg, t, true, actionqueue.FirstWrite, actionqueue.File(uint64(ino)))
	fd, _, err := c.dl.openForWrite(c.path(id), diskio.Program)
	if err != nil {
		return fw, err
	}
	defer fd.Close()
	if err := c.ev.punchUnrecorded(fd, g, id, base); err != nil {
		return fw, err
	}
	if err := fd.Truncate(base); err != nil {
		return fw, err
	}
	c.room.Changed()
	if err := diskio.Sync(fd, diskio.Program); err != nil {
		return fw, fmt.Errorf("sync %s: %w", id, err)
	}

	c.mu.Lock()
	recorded := g.roomOf()
	g.extentPageReserved = false
	c.mu.Unlock()
	c.room.Release(recorded)

	c.room.Worths().Forget(ino)
	return fw, nil
}

func (e *evictions) stopForHandOver(g *gen) ([]*fetch, chan struct{}) {
	e.c.mu.Lock()
	defer e.c.mu.Unlock()
	g.local = true
	g.handing = make(chan struct{})
	stopping := g.inflight
	g.inflight = nil
	e.c.dl.noteFetching(g)
	for _, fl := range stopping {
		fl.cancel()
	}
	return stopping, g.handing
}

func (r *Reader) handedBack(ctx context.Context) bool {
	c, g := r.c, r.g
	c.mu.Lock()
	handing := g.handing
	c.mu.Unlock()
	if handing == nil {
		return false
	}
	select {
	case <-handing:
	case <-ctx.Done():
		return false
	}
	return !c.dl.isLocal(g)
}

func (e *evictions) punchUnrecorded(fd *os.File, g *gen, id string, base int64) error {
	e.c.mu.Lock()
	unrecorded := g.pieces.Gaps(sparse.Span{Off: 0, End: base})
	e.c.mu.Unlock()
	for _, gap := range unrecorded {

		if err := e.c.opt.puncher.PunchHole(int(fd.Fd()), gap.Off, sparse.PageUp(gap.End)-gap.Off); err != nil {
			return fmt.Errorf("punch %s at %d: %w", id, gap.Off, err)
		}
	}
	return nil
}

func (c *Cache) MarkEdited(ino stored.Ino) error {
	g, err := c.dl.current(ino)
	if err != nil {
		return err
	}
	c.mu.Lock()

	g.local, g.extentPageReserved = true, false
	c.mu.Unlock()
	return nil
}

func (c *Cache) Path(id string) string { return c.path(id) }

func (c *Cache) Dir() string { return c.opt.Dir }

func (c *Cache) LowDisk() bool { return c.room.LowDisk() }

func (c *Cache) Touched(ino stored.Ino) { c.room.Worths().LocalHit(ino) }

func (c *Cache) Changed() { c.room.Changed() }

func (c *Cache) Fetch(ctx context.Context, f File, ranges [][2]int64) error {
	g, err := c.dl.current(f.Ino)
	if err != nil {
		return err
	}
	for _, r := range ranges {

		waits, _, err := c.dl.claim(g, f, sparse.Span{Off: r[0], End: r[1]})
		if errors.Is(err, errSwitched) {
			return ErrStale
		}
		if err != nil {
			return err
		}
		for _, fl := range waits {
			if err == nil {
				err = fl.wait(ctx, fl.End)
			}
			if err == nil {
				err = fl.waitEnd()
			}
			fl.release()
		}
		if err != nil {

			return c.dl.stopped(g, err, ErrStale)
		}
	}
	return nil
}

func (c *Cache) Holds(id string) bool {
	_, err := os.Lstat(c.path(id))
	return err == nil
}

func (c *Cache) Adopt(ino stored.Ino, size int64) error {
	g, err := c.dl.current(ino)
	if err != nil {
		return err
	}
	g.recMu.Lock()
	defer g.recMu.Unlock()
	c.mu.Lock()
	g.local = false
	g.pieces = nil
	n := int64(0)
	if size > 0 {
		g.pieces = sparse.Spans{{Off: 0, End: size}}
		n = sparse.PageUp(size)
		if !g.extentPageReserved {
			g.extentPageReserved = true
			n += sparse.Page()
		}
	}
	c.mu.Unlock()
	c.room.Worths().Adopted(ino, size)
	c.room.Take(n)

	c.ev.refresh(true)
	return nil
}

func (c *Cache) Whole(ino stored.Ino, size int64) (bool, error) {
	g, err := c.dl.current(ino)
	if err != nil {
		return false, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return !g.local && !g.stale && g.pieces.Covers(sparse.Span{Off: 0, End: size}), nil
}
