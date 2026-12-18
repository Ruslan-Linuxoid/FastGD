package localedits

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type bases struct {
	mu     sync.Mutex
	wanted map[stored.Ino]*baseTry
}

type baseTry struct {
	running bool

	failed int
	next   time.Time

	waited int

	again bool
}

func (m *Bases) wantBase(ino stored.Ino) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch try := m.wanted[ino]; {
	case try == nil:
		m.wanted[ino] = &baseTry{}
	case try.running:
		try.again = true
	}
}

func (m *Bases) DueBases() []stored.Ino {
	now := m.opt.Clock.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	running := 0
	for _, try := range m.wanted {
		if try.running {
			running++
		}
	}
	var out []stored.Ino
	for ino, try := range m.wanted {
		if running+len(out) >= maxBaseFetches {

			break
		}
		if !try.running && !now.Before(try.next) {
			try.running = true
			out = append(out, ino)
		}
	}
	return out
}

const maxBaseFetches = 4

func baseRetries() int { return contentcache.TaskRetrySteps() }

func (m *Bases) FetchWanted(ctx context.Context, ino stored.Ino) (gaveUp bool, cause error) {
	err := m.fetchAll(ctx, ino)
	return m.baseTried(ctx, ino, err), err
}

func (m *Bases) WantAgain(ino stored.Ino) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.wanted[ino]; !ok {
		m.wanted[ino] = &baseTry{failed: baseRetries(), next: m.opt.Clock.Now().Add(m.backoff(baseRetries()))}
	}
}

func (m *Bases) backoff(n int) time.Duration {
	if m.opt.RetryAfter > 0 {
		return driveerrors.Backoff(n, m.opt.RetryAfter, m.opt.RetryAfter)
	}
	return driveerrors.Backoff(n, contentcache.TaskRetryFirst, contentcache.TaskRetryMax)
}

func (m *Bases) baseTried(ctx context.Context, ino stored.Ino, err error) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	try := m.wanted[ino]
	if try == nil {
		return false
	}

	wait := func(n int) time.Time { return m.opt.Clock.Now().Add(max(m.backoff(n), driveerrors.WaitAsked(err))) }
	switch {
	case settled(err):
		m.settle(ino, try)
		return false
	case errors.Is(err, ErrBaseLost):
		delete(m.wanted, ino)
		m.opt.Log.Error("fetch the Drive version of a file changed here", "ino", ino, "err", err)
		return false
	case waitsOut(ctx, err):
		try.running = false
		try.waited++
		try.next = wait(try.waited)
		if try.waited > 1 {

			return false
		}
	case turnedDown(err):
		delete(m.wanted, ino)
		return true
	case try.failed >= baseRetries():
		delete(m.wanted, ino)
		return true
	default:
		try.running = false
		try.waited = 0
		try.failed++
		try.next = wait(try.failed)
	}
	if ctx.Err() == nil {
		m.opt.Log.Warn("fetch the Drive version of a file changed here", "ino", ino, "tries", try.failed, "err", err)
	}
	return false
}

func waitsOut(ctx context.Context, err error) bool {
	return ctx.Err() != nil || driveerrors.IsNetwork(err) || driveerrors.IsLoginExpired(err) || errors.Is(err,
		driveerrors.ErrDownloadQuota)
}

func turnedDown(err error) bool {
	return driveerrors.IsDenied(err) || errors.Is(err, driveerrors.ErrAbusive)
}

func (m *Bases) settle(ino stored.Ino, try *baseTry) {
	if try.again {
		m.wanted[ino] = &baseTry{}
		return
	}
	delete(m.wanted, ino)
}

func settled(err error) bool { return err == nil || errors.Is(err, database.ErrNotFound) }
