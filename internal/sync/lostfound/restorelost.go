package lostfound

import (
	"os"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const (
	stepRestoreLink = "restored content named twice"
	stepRestoreRow  = "restored row made"
)

func RestoreSteps() []string { return []string{stepRestoreLink, stepRestoreRow} }

type Restored struct {
	Src  string
	Size int64

	Item stored.Item

	Dirs []string
	Name string

	Was, Why string
	Now      time.Time
}

func (c *Shelf) RestoreLost(l Restored) error {
	src, it, was := l.Src, l.Item, l.Was

	id := drivekinds.LocalKeyFor(src)
	made, err := c.store.Knows(id)
	if err != nil {
		return err
	}
	if made {
		dropFromCopy(c, src, was)
		return nil
	}
	if err := c.edits.Create(id); err != nil {
		return err
	}
	note, err := c.WriteNote(l.Name, was, l.Why, l.Now)
	if err != nil {
		c.log.Warn("write the note beside a file in Lost and Found", "path", was, "err", err)
	}
	if err := linkLost(c, src, id); err != nil {
		return err
	}
	err = c.shown.Made(func(v database.Visible) error {
		return AddLost(c.queue, v, id, l.Dirs, l.Name, it.Mime, l.Size, it.Mtime, note, l.Now)
	})
	if err != nil {
		if rerr := c.local.Drop(id); rerr != nil {
			c.log.Warn("drop the name in the cache of a file that stays in the copy", "path", was, "err", rerr)
		}
		return err
	}
	if err := c.killed(stepRestoreRow); err != nil {
		return err
	}
	dropFromCopy(c, src, was)
	return nil
}

func dropFromCopy(c *Shelf, src, was string) {
	if err := os.Remove(src); err != nil {
		c.log.Warn("the copy keeps a file that is in Lost and Found too", "path", was, "err", err)
	}
}

func linkLost(c *Shelf, src, id string) error {
	if err := c.local.LinkFrom(src, id); err != nil {
		return err
	}
	return c.killed(stepRestoreLink)
}
