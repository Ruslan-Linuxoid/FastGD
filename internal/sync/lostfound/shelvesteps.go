package lostfound

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (c *Shelf) linkShelfID(it stored.Item) (string, error) {
	if it.NeverTried() {
		return "", nil
	}

	id, err := drivekinds.NewLocalKey()
	if err != nil {
		return "", err
	}
	if err := c.killed(stepID); err != nil {
		return "", err
	}
	if err := c.local.LinkLocal(it.Ino, it.ID, id); err != nil {
		return "", err
	}
	return id, c.killed(stepLink)
}

func (c *Shelf) undoShelfNames(it stored.Item, id string, note *Note) {
	if note != nil {

		if uerr := c.local.UnlinkLocal(0, note.ID); uerr != nil {
			c.log.Warn("drop the note of a file that did not go to Lost and Found", "id", it.ID, "err", uerr)
		}
	}
	if id == "" {
		return
	}
	if uerr := c.local.UnlinkLocal(it.Ino, id); uerr != nil {
		c.log.Warn("drop the second name of a file's content", "id", it.ID, "err", uerr)
	}
}

func (c *Shelf) unlinkShelved(it stored.Item, id string) error {
	if id == "" {
		return nil
	}
	err := c.local.UnlinkLocal(it.Ino, it.ID)
	if err == nil {
		if err = c.killed(stepUnlink); err != nil {
			return err
		}
		err = Finished(c.store, id)
	}
	if err != nil {
		c.log.Error("drop the old name of a file's content; the next start drops it", "id", it.ID, "err", err)
	}
	return nil
}

func (c *Shelf) tellShelved(sh Shelved, mv move, withNote bool) {
	as, err := c.store.Path(sh.Lost.ID)
	if err != nil {
		as = drivekinds.LostName
	}
	attrs := []any{"path", mv.was, "as", as, "why", mv.why}
	if mv.hidden != "" {
		attrs = append(attrs, "hidden", mv.hidden)
	}
	c.log.Warn("Drive holds another version of a file changed here, or none: the local version went to Lost and Found",
		attrs...)
	shown := append(sh.Dirs, sh.Lost)
	if withNote {
		shown = append(shown, sh.Note)
	}
	c.shown.Stale(shown...)

	c.shown.Restated(sh.Lost.Ino)
}
