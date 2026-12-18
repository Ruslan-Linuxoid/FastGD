package drivechanges

import (
	"cmp"
	"context"
	"errors"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func hearMixed(f *Changes) {
	for {
		ctx, cf, done, ok := f.cache.NextMixed()
		if !ok {
			return
		}
		go func() {
			defer done()
			f.mixed(ctx, cf)
		}()
	}
}

func (f *Changes) mixed(ctx context.Context, cf contentcache.File) {
	rerr := f.ReadAnew(ctx, cf.ID)

	t, err := f.queue.Acquire(ctx, false, actionqueue.Apply, actionqueue.File(uint64(cf.Ino)))
	if err == nil {
		var it stored.Item
		it, err = f.store.ByIno(cf.Ino)
		if err == nil && !it.ContentLocal() && it.ContentMD5() == cf.MD5 {
			err = f.cache.Invalidate(cf.Ino, cf.ID)
		}
		t.Done()
	}
	if err = cmp.Or(rerr, err); err != nil && ctx.Err() == nil {
		f.log.Warn("read anew a file whose cached content was of another version", "id", cf.ID, "err", err)
	}
}

func (f *Changes) ReadAnew(ctx context.Context, id string) error {
	var objs []actionqueue.Object
	if it, err := f.store.ByID(id); err == nil {
		objs = append(objs, actionqueue.File(uint64(it.Ino)))
	}
	t, err := f.queue.Acquire(ctx, false, actionqueue.ReadAnew, objs...)
	if err != nil {
		return err
	}
	defer t.Done()

	ctx = driveapi.Promptly(ctx)
	rf, err := f.drive.Get(ctx, id)
	if err != nil {
		return err
	}
	_, err = f.applyChanges(ctx, t, []driveapi.Change{{FileID: id, File: rf}}, "", nil)
	return err
}

const readsAnew = 2

func Edit(ctx context.Context, c *Changes, id string, change func() error) error {
	for n := 0; ; n++ {
		err := change()
		if !errors.Is(err, localedits.ErrReadAnew) || n >= readsAnew {
			return err
		}
		if err := c.ReadAnew(ctx, id); err != nil {
			return err
		}
	}
}
