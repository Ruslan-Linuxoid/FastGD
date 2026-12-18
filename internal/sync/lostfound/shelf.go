package lostfound

import (
	"log/slog"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

const (
	stepID     = "key made"
	stepLink   = "content named twice"
	stepRows   = "rows moved"
	stepUnlink = "old name dropped"
)

func ShelveSteps() []string { return []string{stepID, stepLink, stepRows, stepUnlink} }

type Shelf struct {
	store *database.Store

	local *localcontent.Content
	edits *localedits.Files
	shown *kernelview.View

	queue *actionqueue.Queue
	log   *slog.Logger
	clock clock.Clock

	fault func(step string) error
}

type Options struct {
	Store *database.Store
	Local *localcontent.Content
	Edits *localedits.Files
	Shown *kernelview.View
	Queue *actionqueue.Queue
	Log   *slog.Logger
	Clock clock.Clock
}

func New(o Options, fault func(step string) error) *Shelf {
	return &Shelf{store: o.Store, local: o.Local, edits: o.Edits, shown: o.Shown, queue: o.Queue, log: o.Log,
		clock: o.Clock, fault: fault}
}

func (c *Shelf) killed(step string) error {
	if c.fault == nil {
		return nil
	}
	return c.fault(step)
}

func DriveItem(remote *driveapi.File, log *slog.Logger) *stored.Item {
	if remote == nil {
		return nil
	}
	it := filetree.ItemOf(*remote, log)
	it.Trashed = remote.OwnTrashed
	return &it
}
