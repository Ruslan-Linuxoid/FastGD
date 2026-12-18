package foldercopy

import (
	"cmp"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

type Copies struct {
	l       *folderlist.List
	copier  StepTaker
	watcher Watcher

	copyMu   sync.Mutex
	copyTold map[string]string

	copyRefused map[string]string

	backups backups

	mount atomic.Pointer[Mount]
	clock clock.Clock
}

func New(l *folderlist.List, copier StepTaker, watcher Watcher, clk clock.Clock) *Copies {
	return &Copies{l: l, copier: copier, watcher: watcher, clock: cmp.Or[clock.Clock](clk, clock.Real{}),
		copyTold: map[string]string{}, copyRefused: map[string]string{},
		backups: backups{walked: map[string]time.Time{}, changed: map[string]time.Time{}, again: map[string]time.Time{}}}
}

func (m *Copies) Steps() StepTaker { return m.copier }

func (m *Copies) Ready() bool { return m.copier != nil }

func (m *Copies) RefusedFor(target string) string {
	m.copyMu.Lock()
	defer m.copyMu.Unlock()
	return m.copyRefused[target]
}

func (m *Copies) Forget(target string) {
	m.copyMu.Lock()
	defer m.copyMu.Unlock()
	delete(m.backups.walked, target)
	delete(m.backups.changed, target)
	delete(m.backups.again, target)
	delete(m.copyRefused, target)
	for key := range m.copyTold {
		if strings.HasPrefix(key, target+"\x00") {
			delete(m.copyTold, key)
		}
	}
}

func (m *Copies) ForgetTold(target string, ids ...string) {
	m.copyMu.Lock()
	defer m.copyMu.Unlock()
	for _, id := range ids {
		delete(m.copyTold, target+"\x00"+id)
	}
}

func (m *Copies) Refuses(err error) bool {
	return errors.Is(err, ErrNoRoom) || errors.Is(err, folderlist.ErrPlaceTaken)
}
