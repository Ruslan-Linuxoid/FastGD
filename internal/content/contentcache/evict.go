package contentcache

import (
	"errors"
	"io/fs"
	"os"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

const (
	keepEvery = 10 * time.Second
	freeEvery = 500 * time.Millisecond
)

func (e *evictions) keep() {
	defer e.c.dl.wg.Done()
	clk := e.c.opt.Clock
	t := clk.NewTicker(keepEvery)
	defer t.Stop()
	free := clk.NewTicker(freeEvery)
	defer free.Stop()
	reclaim := clk.NewTimer(reclaimAfter)
	defer reclaim.Stop()
	for {
		select {
		case <-e.c.dl.bg.Done():
			return
		case <-t.C():
			e.refresh(true)
			e.trim()
		case <-e.c.room.Trims():
			e.trim()
		case <-free.C():
			e.c.room.WatchFree()
			e.refresh(false)
		case <-reclaim.C():
			if err := e.reclaim(); err != nil {
				e.c.log.Warn("go over the cache's directory", "err", err)
			}
		}
	}
}

func (e *evictions) trim() {
	if err := e.c.room.Trim((*evictor)(e.c)); err != nil && !errors.Is(err, errClosed) {
		e.c.log.Warn("evict from the cache", "err", err)
	}
}

type evictor Cache

func (e *evictor) Held() int64 { return (*Cache)(e).Held() }

func (e *evictor) EvictStrays(need int64) (int64, error) { return (*Cache)(e).ev.evictStrays(need) }

func (e *evictor) EvictPiece(p stored.CachedPiece, value float64) (int64, error) {
	return (*Cache)(e).ev.evictPiece(p, value)
}

func (e *evictions) evictPiece(p stored.CachedPiece, value float64) (int64, error) {
	g, err := e.c.dl.current(p.Ino)
	if err != nil {
		return 0, err
	}
	t, _, ok := e.c.q.Victim(actionqueue.Evict, []actionqueue.Object{actionqueue.File(uint64(p.Ino))})
	if !ok {
		return 0, nil
	}
	defer t.Done()
	s := sparse.PieceSpan(p.Off, p.Len)
	if !e.takeable(g, p, s) {
		return 0, nil
	}
	g.recMu.Lock()
	defer g.recMu.Unlock()
	if err := e.c.opt.Records.DeletePiece(p.Ino, p.Off); err != nil {
		return 0, err
	}
	n, last := e.forgetPiece(g, s)
	if last {
		err = os.Remove(e.c.path(p.ID))
	} else {
		err = e.punch(e.c.path(p.ID), s)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		e.c.log.Warn("cut an evicted piece out of its file", "id", p.ID, "off", s.Off, "err", err)
	}
	e.c.room.Release(n)
	e.c.room.Worths().Evicted(p.Ino, p.Off, value)
	return n, nil
}

func (e *evictions) takeable(g *gen, p stored.CachedPiece, s sparse.Span) bool {
	e.c.mu.Lock()
	defer e.c.mu.Unlock()
	return e.c.gens[p.Ino] == g && !g.local && !g.stale && g.pieces.Index(s) >= 0
}

func (e *evictions) forgetPiece(g *gen, s sparse.Span) (int64, bool) {
	e.c.mu.Lock()
	defer e.c.mu.Unlock()
	g.pieces.Remove(s)
	n := sparse.PageUp(s.Len())

	last := len(g.pieces) == 0 && len(g.inflight) == 0
	if len(g.pieces) == 0 && g.extentPageReserved {
		g.extentPageReserved = false
		n += sparse.Page()
	}
	if last {
		g.synced = false
	}
	return n, last
}
