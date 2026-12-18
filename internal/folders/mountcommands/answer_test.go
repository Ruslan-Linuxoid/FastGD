package mountcommands

import (
	"errors"
	"log/slog"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAnAnswerOfSeveralLinesReachesTheCommandWhole(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "control.sock")
	failed := errors.Join(errors.New("the first failure"), errors.New("the second failure"))
	stop, err := Serve(path, fakeSync{err: failed}, nil, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	line, err := ask(path, "sync", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(line, "the first failure; the second failure") {
		t.Fatalf("the command reads %q, want both failures", line)
	}
}

func TestAStopDoesNotWaitForARequestThatHasNotCome(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "control.sock")
	stop, err := Serve(path, fakeSync{}, nil, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	if _, err := ask(path, "sync", 0); err != nil {
		t.Fatal(err)
	}
	stopped := make(chan struct{})
	go func() {
		stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(requestWait / 2):
		t.Fatalf("the stop waits for a request that has not come, up to %s", requestWait)
	}
}
