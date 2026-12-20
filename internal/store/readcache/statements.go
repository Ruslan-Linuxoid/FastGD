package readcache

import (
	"context"
	"database/sql"
	"sync"
)

const preparedMax = 256

type Statements struct {
	mu sync.Mutex
	by map[string]*sql.Stmt
}

func (s *Statements) Of(db *sql.DB, query string) *sql.Stmt {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.by[query]; ok {
		return st
	}
	if len(s.by) >= preparedMax {
		return nil
	}
	st, err := db.PrepareContext(context.Background(), query)
	if err != nil {

		return nil
	}
	if s.by == nil {
		s.by = map[string]*sql.Stmt{}
	}
	s.by[query] = st
	return st
}

func (s *Statements) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, st := range s.by {
		_ = st.Close()
	}
	s.by = nil
}
