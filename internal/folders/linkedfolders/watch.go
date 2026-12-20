package linkedfolders

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

const watchEvery = time.Second

func (m *Manager) Start(ctx context.Context, mount Mount) error {
	top, err := m.b.mounts.Top(m.l.MountPoint())
	if err != nil {
		return err
	}
	m.b.dev = top.Dev
	m.b.mount.Store(&mount)
	m.copies.Mounted(mount)
	var errs []error
	if m.bind.Ready() {
		for _, r := range m.l.RowsNow() {
			if r.State == folderlist.Pending {
				errs = append(errs, m.promote(ctx, r))
			}
		}
	}

	m.switcher.Resume(ctx)
	m.b.Tick(ctx)
	return errors.Join(errs...)
}

func (m *Manager) promote(ctx context.Context, r folderlist.Row) error {
	t, err := m.b.q.Acquire(ctx, false, actionqueue.MountChange, actionqueue.Place(r.Target))
	if err != nil {
		return err
	}
	defer t.Done()
	to := r
	to.State = folderlist.Bound
	if r.Mode != folderlist.Stream && m.copies.Ready() {
		placed, err := m.copies.CheckPlace(r.Folder, r.Target, r.Mode)
		switch {
		case err == nil:
			to.Target = placed
		case m.copies.Refuses(err):
			to.State, to.Reason = folderlist.Ignored, err.Error()
			m.l.Log().Warn("a copy added before the start is refused: it is ignored", "at", r.Target, "err", err)
		}
	}
	m.l.Lock()
	defer m.l.Unlock()
	if i := slices.Index(m.l.Rows(), r); i >= 0 {
		return m.l.SaveRow(i, to)
	}
	return nil
}

func (b *bindings) Watch(ctx context.Context) {
	tick := b.clock.NewTicker(watchEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C():
			b.Tick(ctx)
		}
	}
}

func (b *bindings) Tick(ctx context.Context) {
	folders := b.mounted()
	if folders == nil || !b.bind.Ready() {
		return
	}
	for _, r := range b.l.RowsNow() {
		if r.State != folderlist.Bound {
			continue
		}
		t, err := b.q.Acquire(ctx, false, actionqueue.Tick, actionqueue.Place(r.Target))
		if err != nil {
			return
		}
		b.look(folders, r)
		t.Done()
	}
}

func (b *bindings) look(folders Mount, r folderlist.Row) {
	f, err := folders.Folder(r.Folder)
	switch {
	case err != nil:
		b.tell(r.Target, "find the folder of a binding", err)
	case f.Gone != "":
		b.ignore(r, f.Gone)
	case r.Mode != folderlist.Stream:

	case r.Step != "":

	default:
		b.keep(r, f)
	}
}

func (b *bindings) ignore(r folderlist.Row, why string) {
	if !b.listed(r) {
		return
	}
	if err := b.bind.Unbind(r.Target); err != nil {
		b.tell(r.Target, "unbind the folder of a binding that left the mount", err)
		return
	}
	b.l.Lock()
	defer b.l.Unlock()
	i := slices.Index(b.l.Rows(), r)
	if i < 0 {
		return
	}
	to := r
	to.State, to.Reason = folderlist.Ignored, why
	b.l.Log().Warn("the folder of a binding left the mount: the binding is undone and ignored from now on",
		"at", r.Target, "why", why)
	if err := b.l.SaveRow(i, to); err != nil {
		b.l.Log().Error("write the list of bindings", "err", err)
	}
}

func (b *bindings) listed(r folderlist.Row) bool { return slices.Contains(b.l.RowsNow(), r) }

func (b *bindings) keep(r folderlist.Row, f folderlist.Folder) {
	if b.boundThere(r.Target, f) {
		b.untold(r.Target)
		return
	}
	if !b.listed(r) {
		return
	}

	if err := b.bind.Unbind(r.Target); err != nil {
		b.tell(r.Target, "unbind a binding that is not of its folder", err)
		return
	}
	if f.Ino == 0 || !b.listed(r) {
		return
	}
	if err := b.bind.At(b.l.Source(f), r); err != nil {
		b.tell(r.Target, bindFolder, err)
		return
	}
	if !b.listed(r) {

		b.undoBind(r.Target)
		return
	}
	b.untold(r.Target)
	b.l.Log().Info("bound a folder of the mount", "folder", f.Path, "at", r.Target)
}

func (b *bindings) boundThere(target string, f folderlist.Folder) bool {
	top, err := b.mounts.Top(target)
	if err != nil || f.Ino == 0 || top.Type != mounttable.MountType || top.Dev != b.dev {
		return false
	}
	was, ok := b.bind.BoundFrom(target)
	return top.Root == filepath.Join("/", f.Path) || ok && (top.Root == was || top.Root == was+deletedRoot)
}

const deletedRoot = "//deleted"

const bindFolder = "bind a folder of the list"

type failure struct {
	what, err   string
	notApproved bool
}

func (b *bindings) tell(target, what string, err error) {
	b.l.Lock()
	defer b.l.Unlock()
	f := failure{what: what, err: err.Error(), notApproved: errors.Is(err, folderlist.ErrNotApproved)}
	if b.told[target] == f {
		return
	}
	b.told[target] = f
	b.l.Log().Error(what, "at", target, "err", err)
}

func (b *bindings) untold(target string) {
	b.l.Lock()
	defer b.l.Unlock()
	delete(b.told, target)
}

func (m *Manager) shown(r folderlist.Row) (folderlist.State, string) {
	if why := m.refusedFor(r); why != "" {
		return folderlist.NotApproved, why
	}
	if f := m.b.told[r.Target]; f.what == bindFolder && r.State == folderlist.Bound && r.Mode == folderlist.Stream {
		return folderlist.NotBound, f.err
	}
	return r.State, r.Reason
}

func (m *Manager) Stop() {
	for _, r := range m.l.RowsNow() {
		if err := m.bind.Unbind(r.Target); err != nil {
			m.l.Log().Error("unbind a folder of the mount", "at", r.Target, "err", err)
		}
	}
	m.bind.Close()
}

func (b *bindings) undoBind(target string) {
	if err := b.bind.Unbind(target); err != nil {
		b.l.Log().Error("unbind a folder of the mount", "at", target, "err", err)
	}
}

func (m *Manager) refusedFor(r folderlist.Row) string {
	if f := m.b.told[r.Target]; f.notApproved {
		return f.err
	}
	if r.Mode == folderlist.Stream {
		return ""
	}
	return m.copies.RefusedFor(r.Target)
}

func (m *Manager) Watch(ctx context.Context) { m.b.Watch(ctx) }
