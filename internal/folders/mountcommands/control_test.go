package mountcommands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv/pipenet"
)

type fakeSync struct {
	left int
	err  error
	hang bool

	entered chan struct{}
	hold    chan struct{}
}

func (s fakeSync) SyncNow(ctx context.Context) (int, error) {
	if s.hang {
		if s.entered != nil {
			close(s.entered)
		}
		<-ctx.Done()
		if s.hold != nil {
			<-s.hold
		}
		return 0, ctx.Err()
	}
	return s.left, s.err
}

func TestAClosedCommandCallsItsRequestOff(t *testing.T) {
	t.Parallel()
	b := &fakeBinder{calledOff: make(chan error, 1)}
	c, place := served(t, b)
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "unix", Socket(c.CacheDir))
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(Ask{Op: OpRemove, Target: place})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintln(conn, mountRequest+string(data)); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if err := <-b.calledOff; !errors.Is(err, context.Canceled) {
		t.Fatalf("the request of a closed command ended with %v", err)
	}
}

func TestControlSocketAnswersASync(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	for name, c := range map[string]struct {
		daemon fakeSync
		req    string
		want   string
	}{
		"all sent":        {fakeSync{}, "sync", "left 0"},
		"some left":       {fakeSync{left: 3}, "sync", "left 3"},
		"failed":          {fakeSync{err: errors.New("the database is closed")}, "sync", "error the database is closed"},
		"unknown request": {fakeSync{}, "reboot", `error unknown request "reboot"`},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "control.sock")
			stop, err := Serve(path, c.daemon, nil, log)
			if err != nil {
				t.Fatal(err)
			}
			got, err := ask(path, c.req, 0)
			if err != nil || got != c.want {
				t.Fatalf("the daemon answered %q: %v, want %q", got, err, c.want)
			}
			stop()
			if _, err := ask(path, c.req, 0); err == nil || !strings.Contains(err.Error(), "the daemon is not running") {
				t.Fatalf("after the stop a request got %v, want it told that no daemon runs", err)
			}
		})
	}
}

func TestControlSocketStopsWithARequestUnderWay(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	path := filepath.Join(t.TempDir(), "control.sock")
	entered := make(chan struct{})
	stop, err := Serve(path, fakeSync{hang: true, entered: entered}, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 1)
	go func() {
		line, _ := ask(path, "sync", 0)
		got <- line
	}()
	<-entered
	stop()
	if line := <-got; !strings.HasPrefix(line, "error ") {
		t.Fatalf("a sync that the stop called off answered %q, want an error", line)
	}
	again, err := Serve(path, fakeSync{}, nil, log)
	if err != nil {
		t.Fatalf("a second run cannot listen where the first did: %v", err)
	}
	again()
}

func TestTheStopOfTheSocketWaitsForTheSyncUnderWay(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ln := pipenet.Listen()
		entered, hold := make(chan struct{}), make(chan struct{})
		stop := server{requestWait: requestWait}.serveOn(ln, fakeSync{hang: true, entered: entered, hold: hold}, nil,
			slog.New(slog.DiscardHandler))
		got := make(chan string, 1)
		go func() {
			conn, err := ln.Dial(t.Context(), "", "")
			if err != nil {
				got <- err.Error()
				return
			}
			defer conn.Close()
			line, _ := converse(conn, "sync", 0)
			got <- line
		}()
		<-entered
		stopped := make(chan struct{})
		go func() {
			stop()
			close(stopped)
		}()

		synctest.Wait()
		select {
		case <-stopped:
			t.Fatal("the stop returned before the sync under way did")
		default:
		}
		close(hold)
		<-stopped
		if line := <-got; !strings.HasPrefix(line, "error ") {
			t.Fatalf("a sync that the stop called off answered %q, want an error", line)
		}
	})
}

func TestTheCommandReadsTheAnswerOfASync(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	for name, c := range map[string]struct {
		daemon fakeSync
		left   int
		reason string
	}{
		"some left": {fakeSync{left: 3}, 3, ""},
		"failed":    {fakeSync{err: errors.New("the database is closed")}, 0, "the daemon answered: the database is closed"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			stop, err := Serve(Socket(dir), c.daemon, nil, log)
			if err != nil {
				t.Fatal(err)
			}
			defer stop()
			left, err := Client{CacheDir: dir}.Sync()
			if left != c.left || (err == nil) != (c.reason == "") || err != nil && err.Error() != c.reason {
				t.Fatalf("the sync told %d left and %v, want %d and %q", left, err, c.left, c.reason)
			}
		})
	}
}
