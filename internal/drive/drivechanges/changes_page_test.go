package drivechanges_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

func TestAFailedPageOfChangesKeepsThePagesBefore(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		token, _, err := s.store.GetState(statekeys.ChangesToken)
		if err != nil {
			t.Fatal(err)
		}
		for i := range 15 {
			s.emu.WriteFile(s.emu.Root(), fmt.Sprintf("f%04d", i), nil)
		}
		var pages atomic.Int32
		s.serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/changes") && pages.Add(1) == 2 {
				http.Error(w, `{"error":{"code":400,"message":"injected"}}`, http.StatusBadRequest)
				return
			}
			s.emu.ServeHTTP(w, r)
		}))
		if err := s.PollChanges(context.Background()); err == nil {
			t.Fatal("a poll whose second page failed went through")
		}
		if got := len(s.names("")); got != 10 {
			t.Fatalf("after the failed page the root lists %d files, want the 10 of the first page", got)
		}
		kept, _, err := s.store.GetState(statekeys.ChangesToken)
		if err != nil || kept == token {
			t.Fatalf("after the failed page the token is %q, as before the poll %q: %v", kept, token, err)
		}
		s.poll()
		if got := len(s.names("")); got != 15 {
			t.Fatalf("after the next poll the root lists %d files, want 15", got)
		}
	}, driveemulator.WithPageMax(10))
}
