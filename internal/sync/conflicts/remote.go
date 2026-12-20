package conflicts

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

func takeRemoteName(v database.Visible, log *slog.Logger, it, theirs stored.Item) error {
	if err := remoteName(v, it, theirs.Name, theirs.Parent); err != nil {
		return err
	}
	log.Warn("an item renamed or moved here was renamed or moved in Drive too: Drive's name and folder stay",
		"id", it.ID, "here", it.Name, "drive", theirs.Name)
	return nil
}

var errOwnerWrote = errors.New("the owner wrote into a file a reseal changed")

func (c *settler) takeRemote(it stored.Item, remote *driveapi.File, resealOnly bool) error {
	taken := false
	err := c.shown.Local(func(v database.Visible) error {
		return c.edits.Recorder.TakeRemote(it, func() error {
			if resealOnly {
				now, err := c.store.ByIno(it.Ino)
				if err != nil {
					return err
				}
				if !now.ResealOnly {
					return errOwnerWrote
				}
			}
			if err := remoteState(v, it.Ino, lostfound.DriveItem(remote, c.log)); err != nil {
				return err
			}
			taken = true
			if !it.ContentLocal() {
				return nil
			}
			return c.killed(stepTakeRemote)
		})
	}, it)

	if taken {
		c.shown.Rewritten(it.Ino)
	}
	return err
}

func (c *settler) remote(ctx context.Context, id string) (*driveapi.File, error) {
	rf, err := c.drive.Get(ctx, id)
	if errors.Is(err, driveerrors.ErrNotFound) {
		return nil, nil
	}
	return rf, err
}

func (c *settler) ShelveOrDrop(ctx context.Context, it stored.Item, remote *driveapi.File, was, why string) error {
	err := c.lost.Shelve(ctx, it, remote, was, why)
	if remote != nil || !errors.Is(err, localedits.ErrBaseLost) {
		return err
	}
	if was == "" {

		var perr error
		if was, perr = lastPath(c.store, it); perr != nil {
			return perr
		}
	}
	c.log.Error("a file changed here was deleted in Drive for good, and the working copy lacks a part of the version "+
		"the change was made on: the change is dropped",
		"path", was, "why", err)
	return c.takeRemote(it, nil, false)
}

func lastPath(store *database.Store, it stored.Item) (string, error) {
	was, err := store.LastPath(it.ID)
	if err != nil {
		return "", fmt.Errorf("read the last path of %s: %w", it.ID, err)
	}
	return cmp.Or(was, it.Name), nil
}
