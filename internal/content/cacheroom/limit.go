package cacheroom

import (
	"fmt"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

const availShare = 5

const (
	driveShare = 10
	driveFloor = 1 << 30
)

const limitEvery = time.Second

const minFree = 500 << 20

type room struct {
	refreshing sync.Mutex
	mu         sync.Mutex

	used  int64
	limit int64

	dirty   int64
	checked time.Time

	said int64
	low  bool

	told   int64
	toldBy string
}

func (c *Room) Used() int64 {
	c.room.mu.Lock()
	defer c.room.mu.Unlock()
	return c.room.used
}

func (c *Room) Limit() int64 {
	c.room.mu.Lock()
	defer c.room.mu.Unlock()
	return c.room.limit
}

func (c *Room) DirtyOver() int64 {
	c.room.mu.Lock()
	defer c.room.mu.Unlock()
	return c.room.dirty - c.room.limit
}

func (c *Room) spaceLimit(used, dirty int64) (limit int64, by string, err error) {
	free, err := c.opt.Disk.Free()
	if err != nil {
		return 0, "", fmt.Errorf("free space: %w", err)
	}
	limit, by = c.opt.Size, "cache_size"
	if disk := (free + used + dirty) / availShare; disk < limit {
		limit, by = disk, "disk"
	}
	if files := c.driveFiles.Load(); files >= 0 {
		if drive := max(files/driveShare, driveFloor); drive < limit {
			limit, by = drive, "drive"
		}
	}
	return limit, by, nil
}

func (c *Room) SetDriveFiles(n int64) { c.driveFiles.Store(n) }

const statBlock = 512

func (c *Room) dirtyRoom() (int64, error) {
	ids, err := c.opt.Records.DirtyIDs()
	if err != nil {
		return 0, err
	}
	var n int64
	for _, id := range ids {
		var st unix.Stat_t
		if err := unix.Stat(PathIn(c.opt.Dir, id), &st); err == nil {
			n += st.Blocks * statBlock
		}
	}
	return n, nil
}

const limitSaidStep = 100

func (c *Room) Refresh(force bool) bool {

	c.room.refreshing.Lock()
	defer c.room.refreshing.Unlock()
	used, due := c.limitDue(force)
	if !due {
		return false
	}
	dirty, err := c.dirtyRoom()
	if err != nil {
		c.opt.Log.Warn("work out the cache limit", "err", err)
		return false
	}
	limit, by, err := c.spaceLimit(used, dirty)
	if err != nil {
		c.opt.Log.Warn("work out the cache limit", "err", err)
		return false
	}
	c.takeLimit(limit, dirty, by)
	return true
}

func (c *Room) limitDue(force bool) (used int64, due bool) {
	c.room.mu.Lock()
	defer c.room.mu.Unlock()
	due = force || c.dirtyMoved.Swap(false) || c.opt.Clock.Now().Sub(c.room.checked) >= limitEvery
	return c.room.used, due
}

func (c *Room) Over(held int64) int64 {
	c.room.mu.Lock()
	defer c.room.mu.Unlock()
	return c.room.used - held - c.room.limit
}

func (c *Room) RoomFor(n, held int64) bool {
	c.room.mu.Lock()
	evictable := c.room.used - held
	c.room.mu.Unlock()
	return n+c.opt.MinFree <= c.free.Load()+max(evictable, 0)
}

func (c *Room) Release(n int64) {
	c.room.mu.Lock()
	c.room.used -= n
	c.room.mu.Unlock()
}

func (c *Room) Take(n int64) {
	c.room.mu.Lock()
	c.room.used += n
	over := c.room.used > c.room.limit
	c.room.mu.Unlock()
	if over {
		c.TrimSoon()
	}
}

func (c *Room) TrimSoon() {
	select {
	case c.trims <- struct{}{}:
	default:
	}
}

func (c *Room) WatchFree() {
	free, err := c.opt.Disk.Free()
	if err != nil {

		c.opt.Log.Warn("read the free space of the disk of the cache", "err", err)
		return
	}
	c.free.Store(free)
	if low := free < c.opt.MinFree; low != c.lowDisk.Swap(low) {
		if low {
			c.opt.Log.Warn("the disk of the cache is nearly full: nothing is downloaded until it has room, reads of what "+
				"is not cached fail",
				"free", free, "least", c.opt.MinFree)
		} else {
			c.opt.Log.Info("the disk of the cache has room again", "free", free)
		}
	}
}

type StatFS string

func (d StatFS) Free() (int64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(string(d), &st); err != nil {
		return 0, err
	}

	return int64(st.Bavail) * st.Bsize, nil
}

func (c *Room) Trims() <-chan struct{} { return c.trims }

func (c *Room) LowDisk() bool { return c.lowDisk.Load() }

func (c *Room) Changed() { c.dirtyMoved.Store(true) }
