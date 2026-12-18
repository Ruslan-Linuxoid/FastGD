package modeswitch

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/foldercopy"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func (m *Switch) ToStream(ctx context.Context, folders foldercopy.Mount, r folderlist.Row) {
	t, err := m.q.Acquire(ctx, false, actionqueue.ToStream, actionqueue.Place(r.Target))
	if err != nil {
		return
	}
	defer t.Done()
	yield := func() error { return t.Yield(ctx) }
	r, f, ok := m.sent(ctx, folders, r, yield)
	if !ok {
		return
	}
	if r, err = m.advance(r, StepEmptying); err != nil {
		m.stepFailed(r, err)
		return
	}
	ready, over := m.emptyPlace(r, m.l.Source(f), yield)
	if !ready {
		return
	}
	if r, err = m.advance(r, StepBinding); err != nil {
		m.stepFailed(r, err)
		return
	}
	m.bindStream(r, over)
}

func (m *Switch) sent(ctx context.Context, folders foldercopy.Mount, r folderlist.Row,
	yield foldercopy.Yield) (folderlist.Row, folderlist.Folder, bool) {
	if !m.switching(r) {
		return r, folderlist.Folder{}, false
	}
	r, err := m.advance(r, StepSending)
	if err != nil {
		m.stepFailed(r, err)
		return r, folderlist.Folder{}, false
	}
	if !m.allSent(ctx, folders, r, yield) {
		return r, folderlist.Folder{}, false
	}
	f, err := folders.Folder(r.Folder)
	if err != nil {
		m.c.Failed(r.Target, "", "read the folder of a copy turned stream", err)
		return r, f, false
	}
	return r, f, f.Gone == "" && f.Ino != 0 && yield() == nil && m.switching(r)
}

func (m *Switch) allSent(ctx context.Context, folders foldercopy.Mount, r folderlist.Row,
	yield foldercopy.Yield) bool {
	left, listed := m.leftAt(folders, r)
	if listed && m.waitsForHeld(r, left) {
		return false
	}
	emptied := listed && len(left) == 0 &&
		slices.Index(SwitchSteps(), r.Step) >= slices.Index(SwitchSteps(), StepEmptying)
	if !emptied && !m.placeSent(ctx, folders, r, yield) {
		return false
	}
	unsent, err := folders.UnsentBelow(r.Folder)
	if err != nil {
		m.c.Failed(r.Target, "", "look at what waits for Drive below the folder", err)
	}
	return err == nil && !unsent
}

func (m *Switch) stepFailed(r folderlist.Row, err error) {
	if !errors.Is(err, errRowChanged) {
		m.c.Failed(r.Target, "", "note the step of a copy turned stream", err)
	}
}

func (m *Switch) waitsForHeld(r folderlist.Row, left []roothelper.LocalEntry) bool {
	taken := func(e roothelper.LocalEntry) bool { return !foldercopy.Held(e) }
	if len(left) == 0 || slices.ContainsFunc(left, taken) || r.Mode == folderlist.Download {
		return false
	}
	m.c.Failed(r.Target, idHeld, "bind the folder of a copy turned stream",
		fmt.Errorf("%w; it holds %s and %d items in all", errHeld, left[0].Rel, len(left)))
	return true
}

const idHeld = "held"

var errHeld = errors.New("the place holds what is not a file of the copy: it is bound once that is gone")

func (m *Switch) leftAt(folders foldercopy.Mount, r folderlist.Row) ([]roothelper.LocalEntry, bool) {
	if m.bind.Ours(r.Target) {
		return nil, false
	}
	f, err := folders.Folder(r.Folder)
	if err != nil {
		m.c.Failed(r.Target, "", "read the folder of a copy turned stream", err)
		return nil, false
	}
	entries, err := m.c.Steps().List(r.Target, m.l.Source(f))
	if err != nil {
		m.c.Failed(r.Target, "", "list the place of a copy turned stream", err)
		return nil, false
	}
	return slices.DeleteFunc(entries, func(e roothelper.LocalEntry) bool { return roothelper.Temp(e.Rel) }), true
}

func (m *Switch) placeSent(ctx context.Context, folders foldercopy.Mount, r folderlist.Row,
	yield foldercopy.Yield) bool {
	if m.bind.Ours(r.Target) {
		m.bindStream(r, r.Over)
		return false
	}
	switch r.Mode {
	case folderlist.Backup:
		return m.c.BackupOnce(ctx, folders, r, yield)
	case folderlist.Mirror:
		return m.c.MirrorOnce(ctx, folders, r, true, yield)
	case folderlist.Stream, folderlist.Download:
	}
	return true
}

const FaultBound = "bound"

func (m *Switch) bindStream(r folderlist.Row, over bool) {
	if !m.switching(r) {
		return
	}
	to := r
	to.Over = over

	if err := m.bindAt(to); err != nil && !m.bind.Ours(r.Target) {
		m.c.Failed(r.Target, "", "bind the folder of a copy turned stream", err)
		return
	}
	if m.fault != nil {
		if err := m.fault(FaultPrefix + FaultBound); err != nil {
			return
		}
	}
	m.l.ForgetCopy(r.Target)
	to.Mode, to.ToStream, to.Step = folderlist.Stream, false, ""
	if err := m.replace(r, to); err != nil {
		m.c.Failed(r.Target, "", "write the list", err)
		return
	}
	m.end(r.Target, folderlist.Stream)
}

func (m *Switch) bindAt(to folderlist.Row) error {
	f, err := m.c.Mount().Folder(to.Folder)
	if err != nil || f.Ino == 0 {
		return err
	}
	return m.bind.At(m.l.Source(f), to)
}

func (m *Switch) switching(r folderlist.Row) bool { return slices.Contains(m.l.RowsNow(), r) }

func (m *Switch) emptyPlace(r folderlist.Row, src string, yield foldercopy.Yield) (ready, over bool) {
	entries, err := m.c.Steps().List(r.Target, src)
	if err != nil {
		m.c.Failed(r.Target, "", "list the place of a copy turned stream", err)
		return false, false
	}
	ours, err := m.c.Holds(r, src)
	if err != nil {
		m.c.Failed(r.Target, "", "read what a copy turned stream put in Drive", err)
		return false, false
	}
	left, failed, stopped := m.takeAllOff(r, src, entries, ours, yield)
	if stopped {
		return false, false
	}
	if left && r.Mode != folderlist.Download {
		m.c.Failed(r.Target, "", "bind the folder of a copy turned stream",
			errHeld)
	}
	return !failed && (!left || r.Mode == folderlist.Download), left
}

func (m *Switch) takeAllOff(r folderlist.Row, src string, entries []roothelper.LocalEntry,
	ours func(roothelper.LocalEntry) (bool, string), yield foldercopy.Yield) (left, failed, stopped bool) {

	holding := map[string]bool{}
	for _, e := range slices.Backward(entries) {
		kept, err := m.takeOff(r, src, e, ours, holding[e.Rel])
		if kept {
			for dir := path.Dir(e.Rel); dir != "." && !holding[dir]; dir = path.Dir(dir) {
				holding[dir] = true
			}
		}
		left = left || kept
		failed = failed || err != nil
		if yield() != nil || !m.switching(r) {
			return left, failed, true
		}
	}
	return left, failed, false
}
