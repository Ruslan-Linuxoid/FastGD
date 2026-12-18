package drivechanges_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type lateAnswer struct {
	late time.Duration
	next http.RoundTripper
}

func (a lateAnswer) RoundTrip(r *http.Request) (*http.Response, error) {
	if trace := httptrace.ContextClientTrace(r.Context()); trace != nil {
		trace.GetConn(r.URL.Host)
		trace.GotConn(httptrace.GotConnInfo{})
		trace.WroteRequest(httptrace.WroteRequestInfo{})
	}
	select {
	case <-time.After(a.late):
		return a.next.RoundTrip(r)
	case <-r.Context().Done():
		return nil, r.Context().Err()
	}
}

func TestInitialLoadWaitsForAListPageDriveAnswersLate(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		const files = 3
		for i := range files {
			s.emu.WriteFile(s.emu.Root(), fmt.Sprintf("f%d", i), nil)
		}

		var pages atomic.Int32
		s.lost.Store(&lostRequests{over: lateAnswer{late: 20 * time.Second, next: s.through},
			match: func(r *http.Request) bool {
				return strings.HasSuffix(r.URL.Path, "/files") && pages.Add(1) == 1
			}})
		s.open()
		if err := s.InitialLoad(context.Background()); err != nil {
			t.Fatalf("a load of the tree with a page Drive answered late: %v", err)
		}
		if got := len(s.names("")); got != files {
			t.Fatalf("the root lists %d files, want %d", got, files)
		}
	})
}

func TestInitialLoadAsksForNoFileIds(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.emu.ResetRequests()
		s.start()
		for _, r := range s.emu.Requests() {
			if strings.HasSuffix(r.Path, "/generateIds") {
				t.Fatalf("a load of the tree asked for fileIds: %s", r.Path)
			}
		}
	})
}
