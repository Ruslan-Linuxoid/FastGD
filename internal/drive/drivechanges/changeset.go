package drivechanges

import (
	"errors"
	"log/slog"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/conflicts"
)

type changeSet struct {
	batch []stored.Change

	touched []stored.Item

	folderMoved bool
	ids         []string

	renamed []stored.Item
	paths   map[stored.Ino]string

	dropped []droppedFile
}

type droppedFile struct{ was, now stored.Item }

func (f *Changes) takeChange(ch driveapi.Change, cs *changeSet) error {
	old, err := f.store.ByID(ch.FileID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {

		return err
	}
	known := err == nil
	cs.ids = append(cs.ids, ch.FileID)
	if known {
		cs.touched = append(cs.touched, old)
		if err := f.noteGoingFolder(ch, old, cs); err != nil {
			return err
		}
	}
	if ch.Removed {
		return f.takeRemoval(ch, old, known, cs)
	}
	return f.takeUpdate(ch, old, known, cs)
}

func (f *Changes) noteGoingFolder(ch driveapi.Change, old stored.Item, cs *changeSet) error {
	if old.Kind != drivekinds.KindDir || !ch.Removed && !ch.File.Trashed || cs.paths != nil {
		return nil
	}
	var err error
	cs.paths, err = filetree.New(f.store).UnuploadedPaths()
	return err
}

func (f *Changes) takeRemoval(ch driveapi.Change, old stored.Item, known bool, cs *changeSet) error {
	cs.folderMoved = cs.folderMoved || known && old.Kind == drivekinds.KindDir
	cs.batch = append(cs.batch, stored.Change{ID: ch.FileID, Removed: true})
	if known {
		return f.edits.Changes.RemoveClean(old)
	}
	return nil
}

func (f *Changes) takeUpdate(ch driveapi.Change, old stored.Item, known bool, cs *changeSet) error {
	it := filetree.ItemOf(*ch.File, f.log)
	cs.touched = append(cs.touched, it)
	if known && conflicts.RenamedBoth(old, it) {
		cs.renamed = append(cs.renamed, it)
	}
	if it.Kind == drivekinds.KindDir && (!known || old.Parent != it.Parent || old.Name != it.Name ||
		old.Trashed != it.Trashed) {
		cs.folderMoved = true
	}
	cs.batch = append(cs.batch, stored.Change{ID: ch.FileID, Item: it})
	if known && kernelview.ContentChanged(old, it) {
		return cs.dropContent(f.edits.Changes, old, it)
	}
	return nil
}

func (cs *changeSet) dropContent(edits *localedits.Changes, old, it stored.Item) error {
	gone, err := edits.DropClean(old, func(now stored.Item) bool { return kernelview.ContentChanged(now, it) })
	if gone {
		cs.dropped = append(cs.dropped, droppedFile{old, it})
	}
	return err
}

func (cs *changeSet) tellDropped(log *slog.Logger) {
	for _, d := range cs.dropped {
		was, now := d.was, d.now
		log.Info("Drive has another version of a file: its cached content and the kernel's pages are dropped",
			"id", now.ID, "name", now.Name, "size_was", was.Size, "size", now.Size, "md5_was", was.MD5, "md5", now.MD5)
	}
}
