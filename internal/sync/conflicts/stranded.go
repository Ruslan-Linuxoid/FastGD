package conflicts

import (
	"context"
	"errors"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

func (c *Resolver) hiddenBy(it stored.Item) error {
	if _, err := c.store.Path(it.ID); errors.Is(err, database.ErrNotShown) {
		return err
	}
	return nil
}

func (c *Resolver) moveStranded(ctx context.Context, it stored.Item, paths map[stored.Ino]string) {
	if it.Service {
		c.dropStrandedService(it)
		return
	}
	was := paths[it.Ino]
	if was == "" {
		var err error
		if was, err = c.store.LastPath(it.ID); err != nil {
			c.log.Warn("find the path of a file whose folder is gone from Drive", "id", it.ID, "err", err)
			return
		}
	}
	c.resolveNow(ctx, it.Ino, was)
}

func (c *Resolver) dropStrandedService(it stored.Item) {
	if err := c.shown.Made(func(v database.Visible) error { return filetree.Trash(v, it.Ino) }); err != nil {
		c.log.Warn("drop a service file of a folder gone from Drive", "id", it.ID, "name", it.Name, "err", err)
		return
	}
	c.ForgetUnused(it.Ino)
}

func (c *Resolver) forgetStrandedDirs(dirs []stored.Item) {
	for range dirs {
		forgot, failed := c.forgetRound(dirs)
		if !forgot && !failed {
			break
		}
	}
}

func (c *Resolver) forgetRound(dirs []stored.Item) (forgot, failed bool) {
	for _, dir := range dirs {

		err := c.shown.Made(func(v database.Visible) error {
			return filetree.Change(v, "forget an empty folder", func(o filetree.Ops) error {
				gone, err := o.ForgetEmpty(dir.Ino)
				forgot = forgot || gone
				return err
			})
		})
		if err != nil {
			failed = true
			c.log.Warn("forget a folder made here under a folder gone from Drive", "id", dir.ID, "err", err)
		}
	}
	return forgot, failed
}

func (c *Resolver) stranded(ctx context.Context, paths map[stored.Ino]string) {
	items, err := filetree.New(c.store).Unuploaded()
	if err != nil {
		c.log.Warn("list what did not reach Drive", "err", err)
		return
	}
	if err := c.killed(StrandedStep); err != nil {
		return
	}
	var dirs []stored.Item
	for _, it := range items {
		hidden := c.hiddenBy(it)
		if hidden == nil {
			continue
		}
		if it.Kind == drivekinds.KindDir {
			dirs = append(dirs, it)
			continue
		}
		c.moveStranded(lostfound.WithHidden(ctx, hidden), it, paths)
	}
	c.forgetStrandedDirs(dirs)
}
