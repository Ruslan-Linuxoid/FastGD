package foldercopy

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

const backupEvery = roothelper.BackupEvery

const settleFor = 500 * time.Millisecond

type Watcher interface {
	Set(roots []roothelper.WatchRoot) error

	Events() <-chan roothelper.WatchEvent
}

type backups struct {
	watched []roothelper.WatchRoot
	walked  map[string]time.Time
	changed map[string]time.Time

	again map[string]time.Time
}

func (m *Copies) BackupChanged(ev roothelper.WatchEvent) {
	m.copyMu.Lock()
	m.backups.changed[ev.Root] = m.clock.Now()
	if ev.Error != "" {

		m.backups.watched, m.backups.again[ev.Root] = nil, m.clock.Now().Add(backupEvery)
	}
	m.copyMu.Unlock()
	if ev.Error != "" {
		m.Failed(ev.Root, "watch", fmt.Sprintf("watch the place of a backup: its changes reach Drive within %v",
			backupEvery), roothelper.Refusal(ev.Error, ev.Code))
	}
}

func (m *Copies) Settle(ctx context.Context, events <-chan roothelper.WatchEvent) bool {
	timer := m.clock.NewTimer(settleFor)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-timer.C():
			return true
		case ev, ok := <-events:
			if !ok {
				return true
			}
			m.BackupChanged(ev)
		}
	}
}

func (m *Copies) BackupDue(target string) bool {
	m.copyMu.Lock()
	defer m.copyMu.Unlock()
	last, walked := m.backups.walked[target]
	_, changed := m.backups.changed[target]
	return !walked || changed || m.clock.Since(last) >= backupEvery
}

func (m *Copies) walkedAt(target string, start time.Time, through bool) {
	m.copyMu.Lock()
	defer m.copyMu.Unlock()
	m.backups.walked[target] = start
	if at, ok := m.backups.changed[target]; ok && through && !at.After(start) {
		delete(m.backups.changed, target)
	}
}

func (m *Copies) WatchBackups() {
	if m.watcher == nil {
		return
	}
	m.l.Lock()
	rows := m.CopyRows()
	m.l.Unlock()
	folders := m.Mount()
	var roots []roothelper.WatchRoot
	for _, r := range rows {
		if !watched(r.Mode) || folders == nil {
			continue
		}
		if f, err := folders.Folder(r.Folder); err == nil && f.Gone == "" && f.Ino != 0 {
			roots = append(roots, roothelper.WatchRoot{Root: r.Target, Source: m.l.Source(f)})
		}
	}
	m.copyMu.Lock()
	roots = slices.DeleteFunc(roots,
		func(r roothelper.WatchRoot) bool { return m.clock.Now().Before(m.backups.again[r.Root]) })
	same := slices.Equal(roots, m.backups.watched)
	m.copyMu.Unlock()
	if same {
		return
	}
	if err := m.watcher.Set(roots); err != nil {
		m.Failed("", "watch", "watch the places of backups", err)
		return
	}
	m.copyMu.Lock()
	m.backups.watched = roots
	m.copyMu.Unlock()
}

func watched(mode folderlist.Mode) bool {
	return mode == folderlist.Backup || mode == folderlist.Mirror
}

func (m *Copies) Events() <-chan roothelper.WatchEvent {
	if m.watcher == nil {
		return nil
	}
	return m.watcher.Events()
}
