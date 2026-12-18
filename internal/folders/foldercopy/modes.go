package foldercopy

import (
	"context"
	"errors"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

type Yield func() error

func (m *Copies) CopyOnce(ctx context.Context, folders Mount, r folderlist.Row, yield Yield) {
	if p, ok := m.newPass(ctx, folders, r); ok {
		p.run(yield)
	}
}

func (m *Copies) BackupOnce(ctx context.Context, folders Mount, r folderlist.Row, yield Yield) bool {
	start := m.clock.Now()
	p, ok := m.newPass(ctx, folders, r)
	if !ok || !p.listPlace() {
		m.walkedAt(r.Target, start, false)
		return false
	}
	p.run(yield)
	p.walked(start)
	return p.found(p.acted)
}

func (m *Copies) MirrorOnce(ctx context.Context, folders Mount, r folderlist.Row, force bool,
	yield Yield) bool {
	if !folders.Polled() {
		return false
	}
	start := m.clock.Now()
	p, ok := m.newPass(ctx, folders, r)
	if !ok || !force && !p.driveChanged() && !m.BackupDue(r.Target) {
		return false
	}
	if !p.listPlace() {
		m.walkedAt(r.Target, start, false)
		return false
	}
	if len(p.local) == 0 && len(p.had) > 0 {
		m.walkedAt(r.Target, start, false)

		m.Failed(r.Target, "", "mirror the place",
			errors.New("the place is empty, as a disk not mounted shows it: nothing of Drive is deleted"))
		return false
	}
	p.run(yield)
	p.walked(start)
	return p.found(p.sent)
}
