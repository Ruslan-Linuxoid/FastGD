package cacheroom

import (
	"cmp"
	"errors"
	"slices"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const evictEvery = 10 * time.Second

type Evictor interface {
	Held() int64

	EvictStrays(need int64) (int64, error)

	EvictPiece(p stored.CachedPiece, value float64) (int64, error)
}

func (c *Room) Worths() *Worths { return &c.worths }

func (c *Room) Trim(ev Evictor) error {
	c.evicting.Lock()
	defer c.evicting.Unlock()
	if early := evictEvery - c.opt.Clock.Since(c.evicted); early > 0 {
		if !c.waiting {
			c.waiting = true
			c.opt.Clock.AfterFunc(early, c.TrimSoon)
		}
		return nil
	}
	c.waiting = false
	over := c.Over(ev.Held())
	if over <= 0 {
		return nil
	}
	c.evicted = c.opt.Clock.Now()
	return c.evict(ev, over)
}

func (c *Room) evict(ev Evictor, need int64) error {
	freed, err := ev.EvictStrays(need)
	if err != nil {
		return err
	}
	need -= freed
	if need <= 0 {
		return nil
	}
	pieces, err := c.opt.Records.CachedPieces()
	if err != nil {
		return err
	}
	c.worths.mu.Lock()
	values := make([]float64, len(pieces))
	order := make([]int, len(pieces))
	for i, p := range pieces {
		values[i], order[i] = c.worths.valueOf(p, c.opt.Unit), i
	}
	c.worths.mu.Unlock()
	slices.SortFunc(order, func(a, b int) int {
		return cmp.Or(cmp.Compare(values[a], values[b]), cmp.Compare(pieces[a].Ino, pieces[b].Ino), cmp.Compare(pieces[a].Off,
			pieces[b].Off))
	})
	var failed []error
	for _, i := range order {
		if need <= 0 {
			break
		}
		n, err := ev.EvictPiece(pieces[i], values[i])
		failed = append(failed, err)
		need -= n
	}
	return errors.Join(failed...)
}
