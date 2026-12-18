package modeswitch

import (
	"context"
	"slices"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func (m *Switch) Resume(ctx context.Context) {
	if m.journal == nil {
		return
	}
	pending, err := m.journal.Switches()
	if err != nil {
		m.l.Log().Error("read the changes of mode that are not ended", "err", err)
		return
	}
	for _, s := range pending {
		if err := m.resume(ctx, s); err != nil {
			m.c.Failed(s.Target, "", "take up the change of the mode of a place", err)
		}
	}
}

func (m *Switch) resume(ctx context.Context, s rootfiles.Switch) error {
	t, err := m.q.Acquire(ctx, false, actionqueue.MountChange, actionqueue.Place(s.Target))
	if err != nil {
		return err
	}
	defer t.Done()
	return m.takeUp(s)
}

func (m *Switch) takeUp(s rootfiles.Switch) error {
	m.l.Lock()
	i := slices.IndexFunc(m.l.Rows(), func(r folderlist.Row) bool { return r.Target == s.Target })
	var r folderlist.Row
	if i >= 0 {
		r = m.l.Rows()[i]
	}
	m.l.Unlock()
	switch {
	case i < 0, r.Mode == s.To && !r.ToStream:

		if r.Step != "" {
			to := r
			to.Step = ""
			if err := m.replace(r, to); err != nil {
				return err
			}
		}
		m.end(s.Target, s.To)
		return nil
	case r.State != folderlist.Bound:
		return nil
	case s.To == folderlist.Stream:
		if r.ToStream {
			return nil
		}
		to := r
		to.ToStream = true
		m.c.ForgetTold(r.Target, idHeld, "")
		return m.replace(r, to)
	case r.Mode == folderlist.Stream:
		return m.streamToCopy(r, s.To)
	}
	return m.copyToCopy(r, s.To)
}
