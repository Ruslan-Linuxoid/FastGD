package contentcache

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/linkspeed"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type downloads struct {
	c *Cache

	genNums atomic.Uint64

	bg     context.Context
	stopBg context.CancelFunc
	wg     sync.WaitGroup
	sem    chan struct{}
	meter  linkspeed.Meter

	fetching map[*gen]struct{}

	hook atomic.Pointer[func(step string, ino stored.Ino)] `testhook:"setHook"`
}

type evictions struct {
	c *Cache

	made map[string]bool

	barred map[string]bool

	strays map[string]int64
}

type checks struct {
	c *Cache

	mixed []File

	heard chan struct{}
}

const (
	stepRoomTaken = "room taken"
	stepCheckDone = "check done"
)

func setHook(c *Cache, fn func(step string, ino stored.Ino)) {
	if fn == nil {
		c.dl.hook.Store(nil)
		return
	}
	c.dl.hook.Store(&fn)
}

func atStep(d *downloads, step string, ino stored.Ino) {
	if fn := d.hook.Load(); fn != nil {
		(*fn)(step, ino)
	}
}
