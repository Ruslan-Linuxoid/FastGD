package drivechanges_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const programLimit = 30 * time.Second

func silentAnswers(gone <-chan struct{}) http.RoundTripper {
	return &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
		ours, theirs := net.Pipe()
		go func() {
			go func() { _, _ = io.Copy(io.Discard, theirs) }()
			<-gone
			_ = theirs.Close()
		}()
		return ours, nil
	}}
}

type lostRequests struct {
	match func(r *http.Request) bool
	over  http.RoundTripper
}

func (s *stand) lose(match func(r *http.Request) bool) {
	gone := make(chan struct{})
	s.t.Cleanup(func() { close(gone) })
	s.lost.Store(&lostRequests{match: match, over: silentAnswers(gone)})
}

func everyRequest(*http.Request) bool { return true }

func heldInBackground(hold func(ctx context.Context) error) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = hold(driveapi.InBackground(context.Background()))
	}()
	synctest.Wait()
	return done
}

func within(t *testing.T, start time.Time, step string) {
	t.Helper()
	if took := time.Since(start); took > programLimit {
		t.Fatalf("%s ended after %v, want within %v", step, took, programLimit)
	}
}

func TestAReadingAnewBehindOneOfTheBackgroundGivesUpInTime(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		id := s.emu.WriteFile(s.emu.Root(), "f.bin", []byte("abc"))
		s.start()
		s.lose(everyRequest)
		start := time.Now()
		background := heldInBackground(func(ctx context.Context) error { return s.ReadAnew(ctx, id) })
		if err := s.ReadAnew(context.Background(), id); err == nil {
			t.Fatal("the reading anew of the program went without the network")
		}
		within(t, start, "the reading anew of the program")
		<-background
	})
}

func TestAReadingAnewBehindTheTreeReadAnewEndsInTime(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		id := s.emu.WriteFile(s.emu.Root(), "f.bin", []byte("abc"))
		s.start()
		s.fields = "another set"
		s.restart()

		s.lose(func(r *http.Request) bool { return strings.HasSuffix(r.URL.Path, "/startPageToken") })
		start := time.Now()
		background := heldInBackground(s.RereadTree)
		if err := s.ReadAnew(context.Background(), id); err != nil {
			t.Fatal(err)
		}
		within(t, start, "the reading anew of the program")
		<-background
	})
}

func TestACreateBehindAMarkOfTheBackgroundEndsInTime(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.sealing()
		folder := s.emu.Mkdir(s.emu.Root(), "New")
		s.start()
		s.lose(everyRequest)
		start := time.Now()
		background := heldInBackground(func(ctx context.Context) error { return s.SwitchSeal(ctx, folder, true) })
		now := time.Now()
		in, err := s.store.ByID(folder)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.edits.Changes.Create(s.store.Visible(), stored.Item{Kind: drivekinds.KindFile, Name: "g.bin",
			Mtime: now, Ctime: now}, in.Ino, time.Hour); err != nil {
			t.Fatal(err)
		}
		within(t, start, "the create of the program")
		<-background
	})
}
