package drivechanges_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
)

func (s *stand) polling(t *testing.T) *clock.Fake {
	t.Helper()
	c := clock.NewFake(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	s.clock = c
	s.start()

	s.emu.ResetRequests()
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		s.PollDrive(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		stop()
		<-done
	})
	return c
}

func (s *stand) polled(t *testing.T, n int) {
	t.Helper()
	for s.changesPages() != n {
		if s.changesPages() > n {
			t.Fatalf("Drive was asked for changes %d times, want %d", s.changesPages(), n)
		}
		time.Sleep(10 * time.Millisecond)
	}
	synctest.Wait()
}

func TestPollsKeepTheirPace(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		c := s.polling(t)
		s.polled(t, 1)

		c.Advance(10*time.Second + 400*time.Millisecond)
		s.polled(t, 2)
		c.Advance(9*time.Second + 600*time.Millisecond)
		s.polled(t, 3)

		for i, gap := range []time.Duration{47 * time.Second, 15 * time.Second} {
			c.Advance(gap)
			s.polled(t, 4+2*i)
			time.Sleep(3 * time.Second)
			c.Advance(9 * time.Second)
			time.Sleep(3 * time.Second)
			if n := s.changesPages(); n != 4+2*i {
				t.Fatalf("within 9 seconds of the poll after a gap of %v there were %d more polls", gap, n-4-2*i)
			}
			c.Advance(time.Second)
			s.polled(t, 5+2*i)
		}
	})
}

func TestChangesArePolledEveryTenSecondsOfTheClock(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		c := s.polling(t)

		s.polled(t, 1)
		for n := 1; n <= 2; n++ {
			c.Advance(9*time.Second + 900*time.Millisecond)
			time.Sleep(1500 * time.Millisecond)
			if got := s.changesPages(); got != n {
				t.Fatalf("%d polls before 10 seconds passed since poll %d", got, n)
			}
			c.Advance(100 * time.Millisecond)
			s.polled(t, n+1)
		}
		for _, r := range s.emu.Requests() {
			if r.Path == "/drive/v3/changes" && r.Query.Get("pageSize") != "1000" {
				t.Fatalf("a poll asked for pages of %q changes", r.Query.Get("pageSize"))
			}
		}
	})
}
