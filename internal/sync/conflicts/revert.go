package conflicts

import (
	"context"
	"fmt"
	"slices"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

func (c *reverter) BaseGivenUp(ctx context.Context, ino stored.Ino, cause error) error {
	it, err := c.store.ByIno(ino)
	if err != nil || !it.Dirty || !it.RExists {
		return err
	}
	if lacks, err := c.edits.Bases.LacksBase(ctx, c.edits.Bases.Local(it)); err != nil || !lacks {
		return err
	}
	rf, err := c.remote(ctx, it.ID)
	if err != nil {
		return err
	}
	return c.shelveAsIs(ctx, it, rf, cause)
}

func (c *reverter) shelveAsIs(ctx context.Context, it stored.Item, rf *driveapi.File, cause error) error {
	was, err := c.store.LastPath(it.ID)
	if err != nil {
		return err
	}
	if moved, err := c.lost.ShelveAsIs(ctx, it, rf, "", lostfound.WhyBaseGivenUp+cause.Error()); err != nil || !moved {
		return err
	}
	c.log.Error("Drive does not give the parts of its version that a file changed here lacks: the local version is in "+
		"Lost and Found",
		"path", was, "err", cause)
	c.keepUndone(was, cause)
	return nil
}

func (c *reverter) Revert(
	ctx context.Context, ino stored.Ino, waiting []stored.Ino, tries int, cause error,
) error {

	defer c.edits.Keeper.Recount()
	it, err := c.store.ByIno(ino)
	if err != nil {
		return err
	}
	was, err := c.store.LastPath(it.ID)
	if err != nil {
		return err
	}
	if err := c.undoChange(ctx, waiting, it, cause); err != nil {
		return err
	}
	c.log.Error("Drive does not take a change made here: it is undone", "path", was, "tries", tries, "err", cause)
	c.keepUndone(was, cause)

	if it.Kind == drivekinds.KindDir {
		return nil
	}
	return c.undoWaiting(it, waiting)
}

func (c *reverter) undoChange(ctx context.Context, waiting []stored.Ino, it stored.Item, cause error) error {
	var err error
	switch {
	case !it.RExists && it.Kind == drivekinds.KindDir:
		err = c.revertFolder(ctx, waiting, it)
	case !it.RExists:
		err = c.lost.Shelve(ctx, it, nil, "", "Drive did not accept the creation of the file: "+cause.Error())
	case it.Dirty && (!it.MetaDirty || !it.TrashedHere()):

		var rf *driveapi.File
		if rf, err = c.drive.Get(ctx, it.ID); err == nil {
			err = c.lost.Shelve(ctx, it, rf, "", "Drive did not accept the change of the file: "+cause.Error())
		}
	default:

		err = c.revertMeta(it)
	}
	return err
}

func (c *reverter) undoWaiting(it stored.Item, waiting []stored.Ino) error {
	var err error
	for _, w := range waiting {
		other, oerr := c.store.ByIno(w)
		if oerr != nil {
			c.log.Error("read a change that waited for one Drive does not take", "ino", w, "err", oerr)
			err = oerr
			continue
		}
		if other.Ino == it.Ino || !other.RExists {
			continue
		}
		if rerr := c.revertMeta(other); rerr != nil {
			c.log.Error("undo a change that waited for one Drive does not take", "id", other.ID, "err", rerr)
			err = rerr
		}
	}
	return err
}

func (c *reverter) revertFolder(ctx context.Context, waiting []stored.Ino, dir stored.Item) error {
	paths, err := filetree.New(c.store).UnuploadedPaths()
	if err != nil {
		return err
	}
	folders, err := c.undoFolderWaiting(ctx, dir, waiting, paths)
	if err != nil {
		return err
	}

	folders = append([]stored.Item{dir}, folders...)
	for _, folder := range slices.Backward(folders) {
		if err := c.forgetRevertedFolder(folder); err != nil {
			return err
		}
	}
	return nil
}

func (c *reverter) undoFolderWaiting(
	ctx context.Context, dir stored.Item, waiting []stored.Ino, paths map[stored.Ino]string,
) ([]stored.Item, error) {
	var folders []stored.Item
	for _, w := range waiting {
		it, err := c.store.ByIno(w)
		switch {
		case err != nil || it.Ino == dir.Ino:
		case it.RExists:

			if err := c.revertMeta(it); err != nil {
				return nil, err
			}
		case it.Kind == drivekinds.KindDir:
			folders = append(folders, it)
		default:
			c.r.resolveNow(ctx, it.Ino, paths[it.Ino])
		}
	}
	return folders, nil
}

func (c *reverter) forgetRevertedFolder(folder stored.Item) error {
	if err := c.trashServiceKids(folder); err != nil {
		return err
	}
	return c.shown.Local(func(v database.Visible) error {
		gone := false
		err := filetree.Change(v, "forget an empty folder", func(o filetree.Ops) (err error) {
			gone, err = o.ForgetEmpty(folder.Ino)
			return err
		})
		if err == nil && !gone {
			err = fmt.Errorf("the folder %s still holds items", folder.Name)
		}
		return err
	}, folder)
}

func (c *reverter) trashServiceKids(folder stored.Item) error {
	kids, err := c.store.Children(folder.ID)
	if err != nil {
		return err
	}
	for _, kid := range kids {
		if !kid.Service || kid.Kind == drivekinds.KindDir {
			continue
		}
		if err := c.shown.Local(func(v database.Visible) error { return filetree.Trash(v, kid.Ino) }, kid.Item); err != nil {
			return err
		}
		c.ForgetUnused(kid.Ino)
	}
	return nil
}

func (c *reverter) revertMeta(it stored.Item) error {

	err := c.shown.Local(func(v database.Visible) error { return revertRow(v, it) },
		it, stored.Item{Parent: it.RParent, Name: it.RName, Mime: it.Mime})
	if err == nil {

		c.shown.Restated(it.Ino)
	}
	return err
}

func (c *reverter) keepUndone(was string, cause error) {
	if err := c.store.SetState(statekeys.Undone, stamps.Of(c.clock.Now(), was+": "+cause.Error())); err != nil {
		c.log.Warn("keep the undone change for status", "err", err)
	}
}

func revertRow(v database.Visible, it stored.Item) error {
	return v.InTx("revert metadata", func(tx database.Tx) error { return tx.RevertMeta(it) })
}
