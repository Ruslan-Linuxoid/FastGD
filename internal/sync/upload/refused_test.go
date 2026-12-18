package upload_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func requireDeniedChange(t *testing.T, code int, reason string, undone bool) {
	t.Helper()
	onStand(t, func(t *testing.T, s *stand) {
		id := s.emu.WriteFile(s.emu.Root(), "a.txt", []byte("a"))
		s.start()
		s.emu.Limits.FailChanges("/drive/v3/files/"+id, code, reason)
		s.emu.ResetRequests()
		ino := s.item("a.txt").Ino
		s.rename("a.txt", "b.txt")
		s.clock.Advance(time.Minute)
		s.round()
		if n := s.sent(); n != 1 {
			t.Fatalf("one round sent %d requests, want one", n)
		}
		names := s.names("")
		if !undone {
			if len(names) != 1 || names[0] != "b.txt" {
				t.Fatalf("after one answer of a busy Drive the root holds %q, want the new name", names)
			}
			s.requireWaits(retryWaits()[0], "the rename", ino)
			return
		}
		s.requireChangeUndone(ino, names)
	})
}

func (s *stand) requireChangeUndone(ino stored.Ino, names []string) {
	s.t.Helper()
	if len(names) != 1 || names[0] != "a.txt" {
		s.t.Fatalf("after the answer the root holds %q, want the name Drive kept", names)
	}
	if it := s.tried(ino); it.MetaDirty || it.Attempts != 0 {
		s.t.Fatalf("the item is left changed=%v with %d failed tries", it.MetaDirty, it.Attempts)
	}
	if what, _, err := s.store.GetState(statekeys.Undone); err != nil || !strings.Contains(what, "b.txt") {
		s.t.Fatalf("the state tells of the undone change %q: %v", what, err)
	}
	s.later()
	s.later()
	if n := s.sent(); n != 1 {
		s.t.Fatalf("%d requests were sent for a change that was undone, want the one", n)
	}
}

func TestDeniedChangeIsUndoneAtOnce(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		code   int
		reason string
		undone bool
	}{
		"403":                {http.StatusForbidden, "insufficientFilePermissions", true},
		"403 of the account": {http.StatusForbidden, "insufficientPermissions", true},
		"404":                {http.StatusNotFound, "notFound", true},
		"409":                {http.StatusConflict, "conflict", true},
		"403 by the rate":    {http.StatusForbidden, "userRateLimitExceeded", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			requireDeniedChange(t, c.code, c.reason, c.undone)
		})
	}
}

func TestDeniedUploadGoesToLostAndFoundAtOnce(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.emu.SetUploadFault(func(string) int { return http.StatusForbidden })
		s.start()
		content := testenv.RandomBytes(3000, 531)
		s.writeFile("", "denied.txt", content)
		s.later()
		if n := s.sent(); n != 1 {
			t.Fatalf("one round sent %d requests, want one", n)
		}
		s.requireShelved("", "denied", ".txt", content)
	})
}
