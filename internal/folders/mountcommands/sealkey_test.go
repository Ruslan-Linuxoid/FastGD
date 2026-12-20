package mountcommands

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fakeTaker struct {
	fakeSync

	key *atomic.Pointer[string]
}

func (f fakeTaker) TakeKey(text string) (taken bool, err error) {
	return f.key.CompareAndSwap(nil, &text), nil
}

func serveKeys(t *testing.T, from uint32) (Client, fakeTaker) {
	t.Helper()
	dir := t.TempDir()
	taker := fakeTaker{key: &atomic.Pointer[string]{}}
	s := server{requestWait: time.Hour, keyFrom: from}
	stop, err := s.serve(Socket(dir), taker, nil, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return Client{CacheDir: dir}, taker
}

func TestAKeyFromAnotherUserIsRefused(t *testing.T) {
	t.Parallel()
	c, taker := serveKeys(t, uint32(os.Getuid())+1)
	err := c.GiveKey("AGE-SECRET-KEY-1")
	if err == nil || !strings.Contains(err.Error(), "alone, not") || taker.key.Load() != nil {
		t.Fatalf("a key of another user: %v, the daemon has %v", err, taker.key.Load())
	}
}

func TestTheDaemonTakesOneKey(t *testing.T) {
	t.Parallel()
	c, taker := serveKeys(t, uint32(os.Getuid()))
	if err := c.GiveKey("first"); err != nil {
		t.Fatal(err)
	}
	if err := c.GiveKey("second"); !errors.Is(err, ErrKeyThere) {
		t.Fatalf("a key over the key: %v, want ErrKeyThere", err)
	}
	if got := taker.key.Load(); got == nil || *got != "first" {
		t.Fatalf("the daemon has %v, want the first key", got)
	}
}

func TestAKeyWithNoDaemonIsNotRunning(t *testing.T) {
	t.Parallel()
	c := Client{CacheDir: filepath.Join(t.TempDir(), "none")}
	if err := c.GiveKey("first"); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("a key with no daemon: %v, want ErrNotRunning", err)
	}
}
