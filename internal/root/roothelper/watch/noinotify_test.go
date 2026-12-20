package watch

import (
	"encoding/json"
	"log/slog"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestAWatchWithNoInotifyTellsTheDaemonOfEachPlaceAndTriesAgain(t *testing.T) {
	s := newStand(t)
	s.put(t, map[string]string{"a.txt": "a"})
	daemon, helper := net.Pipe()
	t.Cleanup(func() { _ = daemon.Close() })
	restore := noMoreFiles(t)
	served := make(chan error, 1)
	go func() {
		served <- serve(s.host, hostPaths{s.host}, helper, slog.New(slog.DiscardHandler), 50*time.Millisecond)
	}()
	go give(t, daemon, Root{Root: s.place, Source: source})
	told := events(daemon)
	next := func() Event {
		t.Helper()
		select {
		case err := <-served:
			restore()
			t.Fatalf("the watch ended: %v", err)
		case ev := <-told:
			return ev
		}
		return Event{}
	}
	ev := next()
	restore()
	if ev.Root != s.place || !strings.Contains(ev.Error, "inotify") ||
		!strings.Contains(ev.Error, "fs.inotify.max_user_instances") {
		t.Fatalf("the daemon was told %+v, want the place %s not watched for the inotify, with the limit to raise",
			ev, s.place)
	}
	for ev.Error != "" {
		ev = next()
	}
	if ev.Root != s.place {
		t.Fatalf("the daemon was told %+v, want a change of the place %s once it is watched", ev, s.place)
	}

	s.host.clock.Advance(TellEvery)
	s.put(t, map[string]string{"b.txt": "b"})
	if ev = next(); ev != (Event{Root: s.place}) {
		t.Fatalf("after a file was written the daemon was told %+v, want a change of the place %s", ev, s.place)
	}
}

func give(t *testing.T, conn net.Conn, roots ...Root) {
	t.Helper()
	if err := json.NewEncoder(conn).Encode(Request{Roots: roots}); err != nil {
		t.Error(err)
	}
}

func events(conn net.Conn) <-chan Event {
	told := make(chan Event, 16)
	go func() {
		dec := json.NewDecoder(conn)
		for {
			var ev Event
			if dec.Decode(&ev) != nil {
				return
			}
			told <- ev
		}
	}()
	return told
}

func noMoreFiles(t *testing.T) (restore func()) {
	t.Helper()
	var was unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NOFILE, &was); err != nil {
		t.Fatal(err)
	}
	free, err := unix.Dup(int(os.Stdin.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	closeFD(free)
	low := was
	low.Cur = uint64(free)
	if err := unix.Setrlimit(unix.RLIMIT_NOFILE, &low); err != nil {
		t.Fatal(err)
	}
	restore = func() {
		if err := unix.Setrlimit(unix.RLIMIT_NOFILE, &was); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(restore)
	return restore
}
