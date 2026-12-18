package contentsource

import (
	"errors"
	"sync"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
)

type goneRevisions struct {
	mu sync.Mutex

	ids map[string]*Reading

	held map[string]string
}

type Reading struct {
	id, rev string

	due    time.Time
	failed int

	running bool
}

func (r *Reading) ID() string { return r.id }

const goneWaitFirst, goneWaitMax = time.Second, 5 * time.Minute

func (s *Source) heldRevision(id, rev string) bool {
	s.gone.mu.Lock()
	defer s.gone.mu.Unlock()
	return rev != "" && s.gone.held[id] == rev
}

func (s *Source) revisionGone(id, rev string) {
	s.gone.mu.Lock()
	defer s.gone.mu.Unlock()
	if s.gone.held[id] == rev || s.gone.ids[id] != nil {
		return
	}
	s.gone.ids[id] = &Reading{id: id, rev: rev}
}

func (s *Source) DueReadings() []*Reading {
	now := s.opt.Clock.Now()
	s.gone.mu.Lock()
	defer s.gone.mu.Unlock()
	var due []*Reading
	for _, r := range s.gone.ids {
		if r.running || now.Before(r.due) {
			continue
		}
		r.running = true
		due = append(due, r)
	}
	return due
}

func (s *Source) ReadingDone(r *Reading, err error, stopping bool) {
	s.gone.mu.Lock()
	defer s.gone.mu.Unlock()
	r.running = false
	if err != nil && !stopping && driveerrors.Passing(err) {
		r.failed++
		wait := driveerrors.Backoff(r.failed, goneWaitFirst, goneWaitMax)
		r.due = s.opt.Clock.Now().Add(max(wait, driveerrors.WaitAsked(err)))
		return
	}
	delete(s.gone.ids, r.id)
	switch {
	case errors.Is(err, driveerrors.ErrNotFound):
		s.opt.Log.Warn("a file whose revision went is gone from Drive", "id", r.id)
	case err != nil && !stopping:
		s.opt.Log.Warn("read anew a file whose revision Drive no longer holds", "id", r.id, "err", err)
	case err == nil:
		s.holdIfStill(r.id, r.rev)
	}
}

func (s *Source) revisionRefused(id, rev string, err error) {
	s.gone.mu.Lock()
	defer s.gone.mu.Unlock()
	if s.gone.held[id] == rev {
		return
	}
	s.gone.held[id] = rev
	s.opt.Log.Warn("Drive refuses the account a revision of a file: the file downloads by its fileId",
		"id", id, "revision", rev, "err", err)
}

func (s *Source) holdIfStill(id, rev string) {
	if it, err := s.opt.Store.ByID(id); err != nil || it.Rev != rev {
		return
	}
	s.gone.held[id] = rev
	s.opt.Log.Warn("Drive names as the head of a file a revision it does not give: the file downloads by its fileId",
		"id", id, "revision", rev)
}
