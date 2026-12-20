package lostfound

import (
	"context"
	"path"
	"strings"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const (
	WhyBaseGivenUp = "the file was changed here, and Drive did not give the parts of its version that the upload " +
		"lacked; the parts that could not be downloaded from Drive are empty in this copy. The last answer of Drive: "
	WhyChangedInDrive = "the file was changed here, and meanwhile another version of it appeared in Drive"
	WhyGoneInDrive    = "the file was changed here, and meanwhile it was deleted in Drive"
	WhyFolderGone     = "the file was changed here, and the folder it was in left Drive"
)

func noteName(name string) string { return name + " (note).txt" }

func (c *Shelf) WriteNote(name, was, why string, now time.Time) (*Note, error) {
	text := "File: " + name + "\n" +
		"Was in Drive: " + was + "\n" +
		"Moved here: " + now.Local().Format("2006-01-02 15:04:05 -0700") + "\n" +
		"Reason: " + why + "\n"

	id, err := drivekinds.NewLocalKey()
	if err != nil {
		return nil, err
	}
	if err := c.local.PutLocal(id, []byte(text)); err != nil {
		return nil, err
	}
	return &Note{ID: id, Name: noteName(name), Size: int64(len(text))}, nil
}

func Conflicted(name string, at time.Time) string {
	ext := path.Ext(name)
	if ext == name {

		ext = ""
	}
	return strings.TrimSuffix(name, ext) + " (conflict " + at.Local().Format("2006-01-02 15-04-05") + ")" + ext
}

func (c *Shelf) Shelve(ctx context.Context, it stored.Item, remote *driveapi.File, was, why string) error {
	_, err := c.shelve(ctx, it, true, remote, was, why)
	return err
}

func (c *Shelf) ShelveAsIs(ctx context.Context, it stored.Item, remote *driveapi.File, was, why string) (
	bool, error,
) {
	return c.shelve(ctx, it, false, remote, was, why)
}

func (c *Shelf) shelve(ctx context.Context, it stored.Item, fetch bool, remote *driveapi.File, was, why string) (
	bool, error,
) {
	return c.edits.Recorder.Shelve(ctx, it, fetch,
		func(it stored.Item, rows func(record func() error) error) (stored.Item, error) {
			if was == "" {
				var err error
				if was, err = c.store.LastPath(it.ID); err != nil {
					return stored.Item{}, err
				}
			}
			mv := move{was: was, why: why, hidden: hiddenOf(ctx)}
			var lost stored.Item
			err := c.shown.Local(func(v database.Visible) (err error) {
				lost, err = c.shelveRows(v, it, rows, remote, mv)
				return err
			}, it)
			return lost, err
		})
}

func (c *Shelf) shelveRows(v database.Visible, it stored.Item, rows func(record func() error) error,
	remote *driveapi.File, mv move,
) (stored.Item, error) {
	id, err := c.linkShelfID(it)
	if err != nil {
		return stored.Item{}, err
	}
	now := c.clock.Now()
	name := Conflicted(it.Name, now)
	note, err := c.WriteNote(name, mv.was, mv.why, now)
	if err != nil {
		c.log.Warn("write the note beside a file in Lost and Found", "path", mv.was, "err", err)
	}
	var sh Shelved
	err = rows(func() error {
		var err error
		sh, err = MoveIn(v, it, id, PathDirs(mv.was), name, DriveItem(remote, c.log), note, now)
		return err
	})
	if err != nil {
		c.undoShelfNames(it, id, note)
		return stored.Item{}, err
	}
	if err := c.killed(stepRows); err != nil {
		return stored.Item{}, err
	}
	if err := c.unlinkShelved(it, id); err != nil {
		return stored.Item{}, err
	}
	c.tellShelved(sh, mv, note != nil)
	return sh.Lost, nil
}

func (c *Shelf) Resume() error {
	moved, err := Unfinished(c.store)
	if err != nil {
		return err
	}
	for as, had := range moved {
		if err := c.local.UnlinkShared(had, as); err != nil {
			return err
		}
		if err := Finished(c.store, as); err != nil {
			return err
		}
	}
	return nil
}

func PathDirs(was string) []string {
	dir := path.Dir(was)
	if dir == "." {
		return nil
	}
	return strings.Split(dir, "/")
}
