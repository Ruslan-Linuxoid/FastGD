package contentcache

import (
	"context"
	"errors"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

const (
	TaskRetryFirst = 2 * time.Second
	TaskRetryMax   = 10 * time.Minute
)

func TaskRetrySteps() int {
	n := 0
	for wait := TaskRetryFirst; wait < TaskRetryMax; wait *= 2 {
		n++
	}
	return n
}

func (d *downloads) claim(g *gen, f File, want sparse.Span) ([]*fetch, bool, error) {
	d.c.mu.Lock()
	defer d.c.mu.Unlock()
	if d.c.closed {
		return nil, false, errClosed
	}
	if err := g.refuses(f); err != nil {
		return nil, false, err
	}
	var waits []*fetch
	for _, fl := range g.inflight {
		if fl.Off < want.End && fl.End > want.Off {
			waits = append(waits, fl)
		}
	}
	gaps := g.missing(want)
	for _, gap := range gaps {
		waits = append(waits, d.start(g, f, gap, false))
	}
	for _, fl := range waits {
		fl.hold()
	}
	return waits, len(gaps) > 0, nil
}

func (d *downloads) start(g *gen, f File, s sparse.Span, prefetch bool) *fetch {

	ctx, cancel := context.WithCancel(d.bg)
	fl := &fetch{
		Span: s, prefetch: prefetch, cancel: cancel,
		wanted: make(chan struct{}), tick: make(chan struct{}), refs: 1,
	}
	g.inflight = append(g.inflight, fl)
	d.noteFetching(g)
	d.wg.Go(func() {
		d.download(ctx, g, f, fl)
	})
	return fl
}

func (d *downloads) prefetch(g *gen, f File, s sparse.Span) {
	if s.Len() <= 0 || s.Off >= f.Base {
		return
	}
	want := sparse.PageSpan(s.Off, s.End, f.Base)
	d.c.mu.Lock()
	defer d.c.mu.Unlock()
	if d.c.closed || g.stale || g.local {
		return
	}
	for _, gap := range g.missing(want) {
		d.start(g, f, gap, true)
	}
}

func (d *downloads) download(ctx context.Context, g *gen, f File, fl *fetch) {
	defer fl.cancel()
	err := d.fill(ctx, g, f, fl)
	if err == nil {
		err = d.record(g, f, fl)
		if err != nil && !errors.Is(err, errSwitched) {
			d.c.log.Warn("keep a downloaded piece", "id", f.ID, "off", fl.Off, "err", err)
		}
	}
	if err != nil {
		d.c.mu.Lock()
		g.drop(fl)
		d.noteFetching(g)
		d.c.mu.Unlock()
		fl.mu.Lock()
		fl.failed = &failedFetch{c: d.c, g: g, f: f}
		fl.mu.Unlock()
	}
	fl.finish(err)
	fl.release()
}

type failedFetch struct {
	c *Cache
	g *gen
	f File
}

func (d *downloads) dropLater(g *gen, f File, fl *fetch) {
	d.c.mu.Lock()
	defer d.c.mu.Unlock()
	if !d.c.closed {
		d.wg.Go(func() { d.dropFetch(g, f, fl) })
	}
}

func (d *downloads) dropFetch(g *gen, f File, fl *fetch) {
	if fl.reserved.Load() == 0 {
		return
	}

	t := d.c.act(false, actionqueue.Invalidate, f.Ino)
	d.c.mu.Lock()
	var cut []sparse.Span
	if d.c.gens[f.Ino] == g && !g.stale && !g.local {

		arrived := fl.arrivedSpan()
		arrived.End = sparse.PageUp(arrived.End)
		for _, gap := range g.pieces.Gaps(arrived) {
			cut = append(cut, g.missing(gap)...)
		}
	}
	d.c.mu.Unlock()
	for _, s := range cut {
		if err := d.c.ev.punch(d.c.path(f.ID), s); err != nil {
			d.c.log.Warn("cut a failed download out of its file", "id", f.ID, "off", s.Off, "err", err)
		}
	}
	t.Done()
	d.c.room.Release(fl.reserved.Load())
}
