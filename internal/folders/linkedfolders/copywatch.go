package linkedfolders

import (
	"context"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

const defaultCopyEvery = 10 * time.Second

func (m *Manager) CopyWatch(ctx context.Context) {
	tick := m.b.clock.NewTicker(m.copyEvery)
	defer tick.Stop()
	events := m.copies.Events()
	for {
		m.copies.WatchBackups()
		m.copyAll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C():
		case <-m.kick:
		case ev, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			m.copies.BackupChanged(ev)
			if !m.copies.Settle(ctx, events) {
				return
			}
		}
	}
}

func (m *Manager) copyAll(ctx context.Context) {
	m.l.Lock()
	rows := m.copies.CopyRows()
	m.l.Unlock()
	folders := m.b.mounted()
	if folders == nil || !m.copies.Ready() {
		return
	}
	for _, r := range rows {
		if r.ToStream {
			m.switcher.ToStream(ctx, folders, r)
		} else if !m.copyOnce(ctx, folders, r) {
			return
		}
	}
}

func (m *Manager) copyOnce(ctx context.Context, folders Mount, r folderlist.Row) bool {
	if r.Mode == folderlist.Backup && !m.copies.BackupDue(r.Target) {
		return true
	}
	t, err := m.b.q.Acquire(ctx, false, actionqueue.CopyPass, actionqueue.Place(r.Target))
	if err != nil {
		return false
	}
	defer t.Done()
	yield := func() error { return t.Yield(ctx) }
	switch r.Mode {
	case folderlist.Mirror:
		m.copies.MirrorOnce(ctx, folders, r, false, yield)
	case folderlist.Backup:
		m.copies.BackupOnce(ctx, folders, r, yield)
	default:
		m.copies.CopyOnce(ctx, folders, r, yield)
	}
	return true
}
