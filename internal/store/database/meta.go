package database

import (
	"errors"
	"sync/atomic"

	_ "modernc.org/sqlite"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/readcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

var ErrNotFound = errors.New("not found")

var ErrNotShown = errors.New("not shown in the mount")

type Store struct {
	w conn
	r conn

	path string

	Listed readcache.Listing

	fault atomic.Pointer[func(step string, it stored.Item) error] `testhook:"FailItemReads betweenReads"`
}

const (
	stepRead = "read"

	stepBetweenReads = "between reads"
)

func FailItemReads(s *Store, fn func(stored.Item) error) {
	s.over(stepRead, func(it stored.Item) error {
		if fn == nil {
			return nil
		}
		return fn(it)
	})
}

func betweenReads(s *Store, fn func()) {
	s.over(stepBetweenReads, func(stored.Item) error {
		if fn != nil {
			fn()
		}
		return nil
	})
}

func (s *Store) over(step string, fn func(it stored.Item) error) {
	prev := s.fault.Load()
	fault := func(at string, it stored.Item) error {
		if at == step {
			return fn(it)
		}
		if prev == nil {
			return nil
		}
		return (*prev)(at, it)
	}
	s.fault.Store(&fault)
}

func (s *Store) hook(step string, it stored.Item) error {
	if f := s.fault.Load(); f != nil {
		return (*f)(step, it)
	}
	return nil
}
