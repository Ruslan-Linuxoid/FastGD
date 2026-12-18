package conflicts

import (
	"context"
	"errors"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

func (c *Resolver) Resolve(ctx context.Context, it stored.Item) (bool, stored.Item, error) {
	if !it.InDrive() {
		return false, it, nil
	}
	rf, err := c.remote(ctx, it.ID)
	if err != nil {
		return false, it, err
	}
	if done, err := c.giveWay(ctx, it, rf); done {
		return true, it, err
	}
	return c.takeRenamedInDrive(it, rf)
}

func (c *Resolver) giveWay(ctx context.Context, it stored.Item, rf *driveapi.File) (bool, error) {
	if rf == nil || rf.Trashed {
		return true, c.giveWayToGone(ctx, it, rf)
	}
	if it.Kind != drivekinds.KindFile || rf.MD5 == it.MD5 {
		return false, nil
	}
	switch {

	case it.TrashedHere():
		c.log.Warn("a file deleted here was changed in Drive: it is back with Drive's version", "id", it.ID, "name", rf.Name)
		return true, c.takeRemote(it, rf, false)
	case it.Dirty:
		return true, giveWayChanged(ctx, c, it, rf)
	}
	return false, nil
}

func giveWayChanged(ctx context.Context, c *Resolver, it stored.Item, rf *driveapi.File) error {
	if own, err := c.ownUpload(ctx, it, rf); own || err != nil {
		return err
	}
	if gave, err := resealGivesWay(c, it, rf); gave {
		return err
	}
	err := c.lost.Shelve(ctx, it, rf, "", lostfound.WhyChangedInDrive)
	if !errors.Is(err, localedits.ErrBaseLost) {
		return err
	}
	return c.Undo.shelveAsIs(ctx, it, rf, err)
}

func resealGivesWay(c *Resolver, it stored.Item, rf *driveapi.File) (bool, error) {
	if !it.ResealOnly {
		return false, nil
	}
	err := c.killed(stepResealGivesWay)
	if err == nil {
		err = c.takeRemote(it, rf, true)
	}
	return !errors.Is(err, errOwnerWrote), err
}

func (c *Resolver) giveWayToGone(ctx context.Context, it stored.Item, rf *driveapi.File) error {
	deleted := it.TrashedHere()
	if it.Kind == drivekinds.KindFile && it.Dirty && !deleted {
		if gave, err := resealGivesWay(c, it, rf); gave {
			return err
		}
		return c.ShelveOrDrop(ctx, it, rf, "", lostfound.WhyGoneInDrive)
	}
	if !deleted {
		c.log.Warn("an item changed here is deleted in Drive: it stays deleted", "id", it.ID, "name", it.Name)
	}
	return c.takeRemote(it, rf, false)
}

func (c *Resolver) takeRenamedInDrive(it stored.Item, rf *driveapi.File) (bool, stored.Item, error) {
	theirs := filetree.ItemOf(*rf, c.log)
	if !RenamedBoth(it, theirs) {
		return false, it, nil
	}
	if err := c.shown.Local(func(v database.Visible) error { return takeRemoteName(v, c.log, it, theirs) }, it,
		theirs); err != nil {
		return false, it, err
	}
	now, err := c.store.ByIno(it.Ino)
	if err != nil {
		return false, it, err
	}
	return !now.AheadOfDrive(), now, nil
}

func RenamedBoth(mine, theirs stored.Item) bool {
	there := theirs.Name != mine.RName || theirs.Parent != mine.RParent
	return mine.RenamedHere() && there && (theirs.Name != mine.Name || theirs.Parent != mine.Parent)
}

func (c *Resolver) ResolveChanged(
	ctx context.Context, applied []stored.Applied, renamed []stored.Item, paths map[stored.Ino]string,
) {
	for _, theirs := range renamed {
		mine, err := c.store.ByID(theirs.ID)
		if err == nil {
			err = c.shown.Local(func(v database.Visible) error { return takeRemoteName(v, c.log, mine, theirs) }, mine, theirs)
		}
		if err != nil {
			c.log.Warn("give an item renamed here and in Drive the name and folder of Drive", "id", theirs.ID,
				"err", err)
		}
	}
	for _, a := range applied {
		if a.After != nil && a.After.Waits() {
			c.resolveNow(ctx, a.After.Ino, "")
		}
	}
	c.stranded(ctx, paths)
}

func (c *Resolver) resolveNow(ctx context.Context, ino stored.Ino, was string) {
	t, _, taken := c.queue.Victim(actionqueue.Conflict, []actionqueue.Object{actionqueue.File(uint64(ino))})
	if !taken {
		return
	}

	defer c.ForgetUnused(ino)
	defer t.Done()
	it, err := c.store.ByIno(ino)
	if err == nil {
		it, err = c.edits.Recorder.RecordPending(it)
	}
	if err == nil {
		var waits bool
		if waits, err = c.waitsForBase(ctx, it); waits {
			return
		}
	}
	if err == nil {
		err = c.settle(ctx, it, was)
	}
	if err != nil && ctx.Err() == nil {
		c.log.Warn("settle an item changed here and in Drive", "ino", ino, "err", err)
	}
}

func (c *Resolver) waitsForBase(ctx context.Context, it stored.Item) (bool, error) {
	if it.Base <= 0 {
		return false, nil
	}
	lacks, err := c.edits.Bases.LacksBase(ctx, localedits.Local{Ino: it.Ino, ID: it.ID})
	return err == nil && lacks, err
}

func (c *Resolver) settle(ctx context.Context, it stored.Item, was string) error {
	switch {
	case was == "":
		_, _, err := c.Resolve(ctx, it)
		return err
	case it.Trashed:
		return nil
	case it.RExists:
		rf, err := c.remote(ctx, it.ID)
		if err != nil {
			return err
		}
		return c.ShelveOrDrop(ctx, it, rf, was, lostfound.WhyFolderGone)
	default:
		return c.lost.Shelve(ctx, it, nil, was, lostfound.WhyFolderGone)
	}
}
