package modeswitch

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/foldercopy"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

const (
	SwitchedCopy      = "switched: the folder is being copied"
	SwitchedRules     = "switched: the files stay at the place, under the rules of the mode"
	SwitchingToStream = "switching: what waits for Drive goes first, then the files leave the place, " +
		"and then the folder is bound there"
)

type Journal interface {
	SwitchStep(target, step string) error
	SwitchDone(target string, to folderlist.Mode) error
	Switches() ([]rootfiles.Switch, error)
}

type Switch struct {
	l    *folderlist.List
	c    *foldercopy.Copies
	bind *Binding

	journal Journal

	q *actionqueue.Queue

	fault func(step string) error
}

func New(l *folderlist.List, c *foldercopy.Copies, bind *Binding, q *actionqueue.Queue, journal Journal,
	fault func(step string) error) *Switch {
	return &Switch{l: l, c: c, bind: bind, q: q, journal: journal, fault: fault}
}

func (m *Switch) SetMode(ctx context.Context, target string, mode folderlist.Mode) (string, error) {
	if err := m.l.Refusal(); err != nil {
		return "", err
	}
	target = folderlist.PlaceOf(target)
	t, err := m.q.Acquire(ctx, true, actionqueue.MountChange, actionqueue.Place(target))
	if err != nil {
		return "", err
	}
	defer t.Done()
	r, err := m.rowAt(target)
	if err != nil {
		return "", err
	}
	switch {
	case r.Mode == mode && !r.ToStream:
		return "the mode is " + mode.Name() + " already", nil
	case mode == folderlist.Stream && r.ToStream:
		return SwitchingToStream, nil
	case mode == folderlist.Stream:
		to := r
		to.ToStream, to.Step = true, ""
		m.c.ForgetTold(target, idHeld, "")
		return SwitchingToStream, m.replace(r, to)
	case r.Mode == folderlist.Stream:
		return SwitchedCopy, m.streamToCopy(r, mode)
	}
	return SwitchedRules, m.rulesOf(ctx, r, mode, func() error { return t.Yield(ctx) })
}

func (m *Switch) rowAt(target string) (folderlist.Row, error) {
	m.l.Lock()
	defer m.l.Unlock()
	i := slices.IndexFunc(m.l.Rows(), func(r folderlist.Row) bool { return r.Target == target })
	if i < 0 {
		return folderlist.Row{}, fmt.Errorf("%s is not in the list", target)
	}
	r := m.l.Rows()[i]
	if r.State != folderlist.Bound {
		return folderlist.Row{}, fmt.Errorf("%s is %s: its mode changes once it is bound", target, r.State)
	}
	return r, nil
}

var errRowChanged = errors.New("the row of the list changed meanwhile")

func (m *Switch) replace(was, to folderlist.Row) error {
	m.l.Lock()
	defer m.l.Unlock()
	i := slices.Index(m.l.Rows(), was)
	if i < 0 {
		return errRowChanged
	}
	return m.l.SaveRow(i, to)
}

func (m *Switch) advance(r folderlist.Row, step string) (folderlist.Row, error) {
	if slices.Index(SwitchSteps(), r.Step) >= slices.Index(SwitchSteps(), step) {
		return r, nil
	}
	return m.note(r, step)
}

func (m *Switch) note(r folderlist.Row, step string) (folderlist.Row, error) {
	if m.journal != nil {
		if err := m.journal.SwitchStep(r.Target, step); err != nil {
			return r, err
		}
	}
	to := r
	to.Step = step
	if err := m.replace(r, to); err != nil {
		return r, err
	}
	if m.fault != nil {
		if err := m.fault(FaultPrefix + step); err != nil {
			return to, err
		}
	}
	return to, nil
}

const FaultPrefix = "switch:"

func (m *Switch) end(target string, to folderlist.Mode) {
	if m.journal == nil {
		return
	}

	err := m.journal.SwitchDone(target, to)
	if err != nil && (to != folderlist.Stream || !errors.Is(err, folderlist.ErrNotApproved)) {
		m.c.Failed(target, "", "end the change of the mode of a place", err)
	}
}

func (m *Switch) copyToCopy(r folderlist.Row, mode folderlist.Mode) error {
	r, err := m.note(r, StepSaving)
	if err != nil {
		return err
	}
	to := r
	to.Mode, to.ToStream, to.Over, to.Step = mode, false, false, ""
	if err := m.replace(r, to); err != nil {
		return err
	}
	m.l.ForgetCopy(r.Target)
	m.end(r.Target, mode)
	return nil
}

func (m *Switch) streamToCopy(r folderlist.Row, mode folderlist.Mode) error {
	r, unbinding, err := m.unbound(r, mode)
	if errors.Is(err, errRowChanged) {
		return err
	}
	if err != nil {
		return m.staysStream(r, unbinding, err)
	}
	to := r
	to.Mode, to.Over, to.Step = mode, false, ""
	if err := m.replace(r, to); err != nil {
		return err
	}
	m.l.ForgetCopy(r.Target)
	m.end(r.Target, mode)
	return nil
}

func (m *Switch) unbound(r folderlist.Row, mode folderlist.Mode) (_ folderlist.Row, unbinding bool, _ error) {
	r, err := m.advance(r, StepUnbinding)
	if err != nil {
		return r, false, err
	}
	if err := m.bind.Unbind(r.Target); err != nil {
		return r, true, err
	}
	if r, err = m.advance(r, StepChecking); err != nil {
		return r, true, err
	}
	placed, err := m.c.CheckPlace(r.Folder, r.Target, mode)
	if err == nil && placed != r.Target {
		err = fmt.Errorf("%s: %w: a link above it leads to %s", r.Target, folderlist.ErrPlaceTaken, placed)
	}
	if err != nil {
		return r, true, err
	}
	r, err = m.advance(r, StepSaving)
	return r, true, err
}

func (m *Switch) staysStream(r folderlist.Row, unbinding bool, why error) error {
	to := r
	to.Step = ""
	if err := m.replace(r, to); err != nil {
		m.l.Log().Error("keep the row of a folder whose mode stayed", "at", r.Target, "err", err)
	}
	if !unbinding {
		return why
	}
	if err := m.bindAt(to); err != nil {
		m.l.Log().Error("bind a folder again after its mode stayed", "at", r.Target, "err", err)
	}
	return why
}
