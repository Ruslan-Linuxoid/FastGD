package upload_test

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func retryWaits() []time.Duration {
	return []time.Duration{time.Second, 8 * time.Second, 64 * time.Second, 512 * time.Second, time.Hour}
}

func (s *stand) sent() int {
	content, metadata := s.uploads()
	return content + metadata
}

func (s *stand) requireBackoffStep(ino stored.Ino, i int, wait time.Duration) {
	s.t.Helper()
	it := s.tried(ino)
	if got := it.NextTry.Sub(s.clock.Now()); got != wait || it.Attempts != i+1 || !strings.Contains(it.LastError,
		"503") {
		s.t.Fatalf("after answer %d the next try is in %v, want %v; %d tries with %q", i+1, got, wait, it.Attempts,
			it.LastError)
	}

	s.clock.Advance(wait - time.Millisecond)
	s.round()
	if n := s.sent(); n != i+1 {
		s.t.Fatalf("before the pause %d was over %d requests were sent, want %d", i+1, n, i+1)
	}
	s.clock.Advance(time.Millisecond)
	s.round()
	if n := s.sent(); n != i+2 {
		s.t.Fatalf("after the pause %d %d requests were sent, want %d", i+1, n, i+2)
	}
}

func TestBusyAnswersUndoAChangeAfterFiveMoreTries(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.emu.SetUploadFault(func(name string) int {
			if name == "busy.txt" {
				return http.StatusServiceUnavailable
			}
			return 0
		})
		s.start()
		content := testenv.RandomBytes(5000, 530)
		ino := s.writeFile("", "busy.txt", content).Ino
		s.later()
		for i, wait := range retryWaits() {
			s.requireBackoffStep(ino, i, wait)
		}
		if names := s.names(""); len(names) != 0 || !s.hasLost() {
			t.Fatalf("after the sixth answer the root holds %q, want Lost and Found alone", names)
		}
		s.requireShelved("", "busy", ".txt", content)
		if len(s.logs("busy.txt")) == 0 {
			t.Fatal("the log does not tell of the file Drive did not take")
		}
		what, _, err := s.store.GetState(statekeys.Undone)
		if err != nil || !strings.Contains(what, "busy.txt") || !strings.Contains(what, "503") {
			t.Fatalf("the state tells of the undone change %q: %v", what, err)
		}
	})
}

func TestUploadGoesThroughOnceDriveIsNotBusy(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		var answers atomic.Int64
		s.emu.SetUploadFault(func(name string) int {
			if name == "late.txt" && answers.Add(1) < 5 {
				return http.StatusServiceUnavailable
			}
			return 0
		})
		s.start()
		ino := s.writeFile("", "late.txt", []byte("late")).Ino
		for range 4 {
			s.later()
		}
		if it := s.tried(ino); !it.Dirty || it.Attempts != 4 {
			t.Fatalf("after 4 answers the file is dirty %v with %d tries", it.Dirty, it.Attempts)
		}
		s.later()
		if f := s.inDrive("late.txt"); string(f.Content) != "late" {
			t.Fatalf("Drive has %q", f.Content)
		}
		s.requireNoLost()
	})
}

func (s *stand) requireWaits(wait time.Duration, what string, inos ...stored.Ino) {
	s.t.Helper()
	for _, ino := range inos {
		if got := s.tried(ino).NextTry.Sub(s.clock.Now()); got != wait {
			s.t.Fatalf("%s: %s waits %v, want %v", what, s.row(ino).Name, got, wait)
		}
	}
}

func TestOperationsOfOneKindShareThePause(t *testing.T) {
	t.Parallel()
	onStand(t, func(_ *testing.T, s *stand) {
		var busy atomic.Bool
		busy.Store(true)
		s.emu.SetUploadFault(func(string) int {
			if busy.Load() {
				return http.StatusServiceUnavailable
			}
			return 0
		})
		s.start()
		a := s.writeFile("", "a.txt", []byte("a")).Ino
		b := s.writeFile("", "b.txt", []byte("b")).Ino
		s.later()
		for _, wait := range retryWaits()[:2] {
			s.requireWaits(wait, "a busy answer to both", a, b)
			s.clock.Advance(wait)
			s.round()
		}

		busy.Store(false)
		s.clock.Advance(retryWaits()[2])
		s.round()
		s.inDrive("a.txt")
		s.inDrive("b.txt")
		busy.Store(true)
		c := s.writeFile("", "c.txt", []byte("c")).Ino
		s.later()
		s.requireWaits(retryWaits()[0], "after an upload went through", c)

		busy.Store(false)
		s.emu.Limits.FailChanges("/drive/v3/files/"+s.row(a).ID, http.StatusServiceUnavailable, "backendError")
		s.rename("a.txt", "renamed.txt")
		s.clock.Advance(retryWaits()[0])
		s.round()
		s.inDrive("c.txt")
		s.requireWaits(retryWaits()[0], "the first busy answer to the rename", a)
	})
}

func TestPreconditionGoesAgainOnceAndThenAsABusyAnswer(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		id := s.emu.WriteFile(s.emu.Root(), "a.txt", []byte("a"))
		s.start()
		s.emu.Limits.FailChanges("/drive/v3/files/"+id, http.StatusPreconditionFailed, "conditionNotMet")
		s.emu.ResetRequests()
		ino := s.item("a.txt").Ino
		s.rename("a.txt", "b.txt")
		s.clock.Advance(time.Minute)
		s.round()
		if it := s.tried(ino); s.sent() != 1 || it.NextTry.After(s.clock.Now()) {
			t.Fatalf("after the first 412: %d requests, the next try at %v, want one and at once", s.sent(),
				it.NextTry)
		}

		s.round()
		for i, wait := range retryWaits() {
			if got := s.tried(ino).NextTry.Sub(s.clock.Now()); got != wait || s.sent() != i+2 {
				t.Fatalf("after %d requests the next try is in %v, want %v after %d", s.sent(), got, wait, i+2)
			}
			s.clock.Advance(wait)
			s.round()
		}
		if n := s.sent(); n != 7 {
			t.Fatalf("%d requests were sent, want the first, the one at once and five more", n)
		}
		if names := s.names(""); len(names) != 1 || names[0] != "a.txt" {
			t.Fatalf("after the last answer the root holds %q, want the name Drive kept", names)
		}
	})
}

func TestFiftiethBusyAnswerOverTheRunsUndoesAChange(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.emu.SetUploadFault(func(string) int { return http.StatusServiceUnavailable })
		s.start()
		content := testenv.RandomBytes(2000, 532)
		s.writeFile("", "busy.txt", content)
		answers := 0
		for run := range 10 {

			for range 5 {
				if names := s.names(""); len(names) != 1 || names[0] != "busy.txt" {
					t.Fatalf("after %d answers, in run %d, the root holds %q", answers, run, names)
				}
				s.clock.Advance(2 * time.Hour)
				s.round()
				answers++
			}
			if run < 9 {
				s.restart()
			}
		}
		if answers != 50 {
			t.Fatalf("scenario not built: %d answers", answers)
		}
		s.requireShelved("", "busy", ".txt", content)
	})
}
