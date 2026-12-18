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

	beforeDone atomic.Pointer[func(stored.Ino)] `testhook:"beforeCheckDone"`
}

func beforeCheckDone(c *Cache, fn func(stored.Ino)) {
	if fn == nil {
		c.ck.beforeDone.Store(nil)
		return
	}
	c.ck.beforeDone.Store(&fn)
}
