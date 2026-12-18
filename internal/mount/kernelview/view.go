package kernelview

import (
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type View struct {
	store Records
	log   *slog.Logger

	out       chan Told
	listening atomic.Bool
	stopped   chan struct{}
	stop      sync.Once

	telling tellings

	hold atomic.Pointer[func(step string) error]
}

const NoteStep = "kernel-note"

func (v *View) Hold(fault func(step string) error) {
	if fault == nil {
		v.hold.Store(nil)
		return
	}
	v.hold.Store(&fault)
}

type Records interface {
	Visible() database.Visible
	ByID(id string) (stored.Item, error)
	ByIno(ino stored.Ino) (stored.Item, error)
	ShownNameOf(it stored.Item) (string, error)
	SiblingNames(parent, base string) ([]string, error)
	Shortcuts() ([]stored.Item, error)
	ShortcutsTo(id string) ([]stored.Item, error)
}

func New(store Records, log *slog.Logger) *View {
	return &View{store: store, log: log, out: make(chan Told), stopped: make(chan struct{})}
}

func (v *View) Wait() { v.telling.Wait() }

const toldWithin = 10 * time.Second

func (v *View) WaitTold() {
	if !v.telling.Begun(toldWithin) {
		v.log.Warn("the kernel was not told of a change in time: a copy may read the name as it was", "within", toldWithin)
	}
}

func (v *View) Made(change func(database.Visible) error) error {
	visible := v.store.Visible()
	err := change(visible)
	if gone := visible.Pruned(); len(gone) > 0 {
		v.telling.Go(func() {
			notes := make([]Note, 0, len(gone))
			for _, g := range gone {
				notes = append(notes, Note{Kind: Entry, Ino: uint64(g.Parent), Name: g.Name})
			}
			v.pass(notes)
		})
	}
	return err
}

func (v *View) Local(change func(database.Visible) error, items ...stored.Item) error {
	folder := false
	var ids []string
	var own []stored.Item
	for _, it := range items {
		if it.ID == "" {
			continue
		}
		ids = append(ids, it.ID)
		folder = folder || it.Kind == drivekinds.KindDir
		if it.Kind == drivekinds.KindShortcut {

			own = append(own, it)
		}
	}
	n, err := v.note(items, ids, folder)
	if err != nil {
		v.log.Warn("shortcuts of a changed item", "err", err)
	}
	n.links = append(own, n.links...)
	if err := v.Made(change); err != nil {
		return err
	}
	after := v.names(n.groups)
	v.telling.Go(func() { v.tell(n, after, nil) })
	return nil
}

func (v *View) Remote(
	items []stored.Item, ids []string, folder bool, apply func(database.Visible) ([]stored.Applied, error),
) ([]stored.Applied, error) {
	n, err := v.note(items, ids, folder)
	if err != nil {
		return nil, err
	}
	var applied []stored.Applied
	err = v.Made(func(visible database.Visible) (err error) {
		applied, err = apply(visible)
		return err
	})
	if err != nil {
		return nil, err
	}
	notes := make([]Note, 0, len(applied))
	for _, a := range applied {
		switch {
		case a.Before != nil && a.After == nil:
			notes = append(notes, Note{Kind: Content, Ino: uint64(a.Before.Ino)})
		case a.Before != nil && ContentChanged(*a.Before, *a.After):
			notes = append(notes, Note{Kind: Content, Ino: uint64(a.After.Ino)})
		case a.Before != nil:
			notes = append(notes, Note{Kind: Attrs, Ino: uint64(a.After.Ino)})
		}
	}
	v.pass(notes)
	v.tell(n, v.names(n.groups), restated(applied))
	return applied, nil
}

func (v *View) Attrs(change func(database.Visible) ([]stored.Ino, error)) error {
	var inos []stored.Ino
	err := v.Made(func(visible database.Visible) (err error) {
		inos, err = change(visible)
		return err
	})
	if err != nil {
		return err
	}
	v.Restated(inos...)
	return nil
}

func (v *View) Restated(inos ...stored.Ino) {
	if len(inos) == 0 {
		return
	}
	v.telling.Go(func() {
		notes := make([]Note, 0, len(inos))
		for _, ino := range inos {
			notes = append(notes, Note{Kind: Attrs, Ino: uint64(ino)})
		}
		v.pass(notes)
	})
}

func (v *View) Stale(items ...stored.Item) {
	var notes []Note
	for _, it := range items {
		parent, err := v.store.ByID(it.Parent)
		if err != nil {
			continue
		}
		if name, err := v.store.ShownNameOf(it); err == nil && name != "" {
			notes = append(notes, Note{Kind: Entry, Ino: uint64(parent.Ino), Name: name})
		}
	}
	v.telling.Go(func() { v.pass(notes) })
}

func (v *View) Named(parent stored.Ino, name string) {
	v.telling.Go(func() { v.pass([]Note{{Kind: Entry, Ino: uint64(parent), Name: name}}) })
}

func (v *View) Rewritten(ino stored.Ino) {
	v.telling.Go(func() { v.pass([]Note{{Kind: Content, Ino: uint64(ino)}}) })
}

func ContentChanged(before, after stored.Item) bool {
	return after.Kind == drivekinds.KindFile && after.Version > before.Version &&
		(before.MD5 != after.MD5 || before.Size != after.Size)
}

func SecondName(dir, it stored.Item) bool {
	return dir.ID == drivekinds.SharedWithMeID && it.Parent != drivekinds.SharedWithMeID
}
