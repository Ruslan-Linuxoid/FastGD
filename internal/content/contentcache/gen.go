package contentcache

import (
	"cmp"
	"os"
	"slices"
	"sync"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type gen struct {
	num uint64

	recMu  sync.Mutex
	pieces sparse.Spans

	joinAt int

	synced bool

	inflight []*fetch
	stale    bool

	fd   *os.File
	refs int

	local bool

	handing chan struct{}

	extentPageReserved bool

	check *check
}

func (d *downloads) newGen(pieces sparse.Spans) *gen {
	return &gen{
		num: d.genNums.Add(1), pieces: pieces, joinAt: joinAbove, synced: len(pieces) > 0,
		extentPageReserved: len(pieces) > 0,
	}
}

func (c *Cache) Generation(ino stored.Ino) (uint64, error) {
	g, err := c.dl.current(ino)
	if err != nil {
		return 0, err
	}
	return g.num, nil
}

func (g *gen) refuses(f File) error {
	switch {
	case g.stale || f.Gen != 0 && f.Gen != g.num:
		return errSwitched
	case g.local:
		return ErrLocal
	}
	return nil
}

func (g *gen) missing(want sparse.Span) []sparse.Span {
	coming := make(sparse.Spans, 0, len(g.inflight))
	for _, fl := range g.inflight {
		coming = append(coming, fl.Span)
	}
	slices.SortFunc(coming, func(a, b sparse.Span) int { return cmp.Compare(a.Off, b.Off) })
	var out []sparse.Span
	for _, gap := range g.pieces.Gaps(want) {
		out = append(out, coming.Gaps(gap)...)
	}
	return out
}

func (g *gen) drop(fl *fetch) {
	g.inflight = slices.DeleteFunc(g.inflight, func(x *fetch) bool { return x == fl })
}

func (d *downloads) noteFetching(g *gen) {
	if len(g.inflight) > 0 {
		d.fetching[g] = struct{}{}
	} else {
		delete(d.fetching, g)
	}
}

func (g *gen) roomOf() int64 {
	n := g.pieces.BytesOn()
	if g.extentPageReserved {
		n += sparse.Page()
	}
	return n
}

func (d *downloads) current(ino stored.Ino) (*gen, error) {
	d.c.mu.Lock()
	g := d.c.gens[ino]
	d.c.mu.Unlock()
	if g != nil {
		return g, nil
	}
	recs, err := d.c.opt.Records.Pieces(ino)
	if err != nil {
		return nil, err
	}
	d.c.mu.Lock()
	defer d.c.mu.Unlock()
	if g := d.c.gens[ino]; g != nil {
		return g, nil
	}
	pieces := make(sparse.Spans, 0, len(recs))
	for _, r := range recs {
		pieces = append(pieces, sparse.PieceSpan(r.Off, r.Len))
	}
	g = d.newGen(pieces)
	d.c.gens[ino] = g
	return g, nil
}

func (c *Cache) Downloading() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, g := range c.gens {
		n += len(g.inflight)
	}
	return n
}
