package contentcache

import (
	"errors"
	"io/fs"
	"os"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func (c *Cache) Invalidate(ino stored.Ino, id string) error {
	return c.ev.replace(ino, id, c.dl.newGen(nil), true)
}

func (c *Cache) Remove(ino stored.Ino, id string) error { return c.ev.replace(ino, id, nil, true) }

func (e *evictions) replace(ino stored.Ino, id string, next *gen, act bool) error {

	old, err := e.c.dl.current(ino)
	if err != nil {
		return err
	}
	if act {
		defer e.c.act(false, actionqueue.Invalidate, ino).Done()
	}

	old.recMu.Lock()
	if err := e.c.opt.Records.DeletePieces(ino); err != nil {
		old.recMu.Unlock()
		return err
	}

	oldFD, _ := os.Open(e.c.path(id))
	freed, oldFD := e.retire(ino, next, oldFD)
	old.recMu.Unlock()
	if oldFD != nil {
		oldFD.Close()
	}
	e.c.room.Release(freed)
	return removeName(e.c.path(id))
}

func (e *evictions) retire(ino stored.Ino, next *gen, oldFD *os.File) (int64, *os.File) {
	e.c.mu.Lock()
	defer e.c.mu.Unlock()
	old := e.c.gens[ino]
	delete(e.c.gens, ino)
	e.c.room.Worths().ForgetVersion(ino)
	if next != nil {
		e.c.gens[ino] = next
	}
	var freed int64
	if old != nil && !old.local {
		freed = old.roomOf()
	}
	if old != nil {
		old.stale = true
		e.c.dl.stopDownloads(old)
	}
	if old != nil && old.refs > 0 && len(old.pieces) > 0 && oldFD != nil {
		old.fd, oldFD = oldFD, nil
	}
	return freed, oldFD
}

func (d *downloads) stopDownloads(old *gen) {
	for _, fl := range old.inflight {
		fl.cancel()
		if got := fl.arrivedSpan(); got.Len() > 0 {
			old.pieces.Add(got)
		}
	}
	old.inflight = nil
	d.noteFetching(old)
}

func (e *evictions) forget(g *gen, ino stored.Ino) error {
	defer e.c.act(false, actionqueue.Invalidate, ino).Done()
	if !e.c.dl.isCurrent(g, ino) {
		return nil
	}
	return e.dropRecords(g, ino)
}

func (e *evictions) dropRecords(g *gen, ino stored.Ino) error {
	g.recMu.Lock()
	defer g.recMu.Unlock()
	if err := e.c.opt.Records.DeletePieces(ino); err != nil {
		return err
	}
	e.c.mu.Lock()
	var freed int64
	if !g.local {
		freed = g.roomOf()
	}
	g.pieces, g.extentPageReserved = nil, false
	e.c.mu.Unlock()
	e.c.room.Worths().Forget(ino)
	e.c.room.Release(freed)
	return nil
}

func removeName(p string) error {
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
