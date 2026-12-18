package contentcache

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/prefetchwindow"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (c *Cache) WindowCap() int64 {
	return prefetchwindow.Cap(c.dl.meter.Amount(c.opt.TransferTime), c.room.Limit(), c.opt.Share)
}

func (d *downloads) windowCapOf(ino stored.Ino) int64 {
	d.c.mu.Lock()
	files := len(d.fetching)
	if _, own := d.fetching[d.c.gens[ino]]; !own {
		files++
	}
	d.c.mu.Unlock()
	return prefetchwindow.Shared(d.c.WindowCap(), files)
}
