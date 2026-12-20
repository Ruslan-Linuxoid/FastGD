//go:build e2e

package e2e

import (
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	fastgd "github.com/Ruslan-Linuxoid/FastGD/internal/base/daemon"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/watch"
)

const helperWithin = 10 * time.Second

type foreignStand struct {
	place, log string
	watches    *roothelper.Watches
}

func newForeignStand(t *testing.T) foreignStand {
	t.Helper()

	d := newDaemon(t, startEmu(t))
	d.start()
	mountIn, source := filepath.Dir(d.mnt), filepath.Join(d.mnt, "My Drive")
	dir := t.TempDir()

	t.Cleanup(func() { rooted(t, func() { _ = os.RemoveAll(dir) }) })
	place := filepath.Join(dir, "place")
	if err := os.Mkdir(place, 0o755); err != nil {
		t.Fatal(err)
	}
	places := filepath.Join(dir, "root", "places.json")
	asRoot(t, "root approves the place, as mount add run as root does", func() {
		if _, err := rootfiles.ApprovePlace(places, rootfiles.Place{Target: place, Mode: folderlist.Backup}); err != nil {
			t.Fatal(err)
		}
	})
	log := filepath.Join(dir, "helper.log")

	h, err := roothelper.StartHelperTo(slog.New(slog.NewTextHandler(os.Stderr, nil)), os.Stderr,
		"/bin/sh", "-c", `exec "$0" "$@" 2>'`+log+`'`, daemonBin(t), fastgd.HelperCommand,
		"--mount-in", mountIn, "--uid", strconv.Itoa(testUID), "--gid", strconv.Itoa(testGID), "--places", places)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	s := foreignStand{place: place, log: log, watches: h.Watches()}
	if err := s.watches.Set([]roothelper.WatchRoot{{Root: place, Source: source}}); err != nil {
		t.Fatal(err)
	}
	if ev := s.next(t, "the change of the place as its watch is set"); ev.Error != "" {
		t.Fatalf("the watch of the place is refused: %+v", ev)
	}
	return s
}

func (s foreignStand) next(t *testing.T, what string) roothelper.WatchEvent {
	t.Helper()
	select {
	case ev := <-s.watches.Events():
		return ev
	case <-fast.After(onFast(helperWithin)):
		t.Fatalf("no event of %s within %v", what, helperWithin)
	}
	return roothelper.WatchEvent{}
}

func (s foreignStand) told() []roothelper.WatchEvent {
	var got []roothelper.WatchEvent

	quiet := fast.After(onFast(3 * watch.TellEvery))
	for {
		select {
		case ev := <-s.watches.Events():
			got = append(got, ev)
		case <-quiet:
			return got
		}
	}
}

func TestAFolderOfAnotherUserAtAPlaceIsNotWatched(t *testing.T) {
	s := newForeignStand(t)
	asRoot(t, "root makes a folder at the place", func() {
		if err := os.Mkdir(filepath.Join(s.place, "of-root"), 0o755); err != nil {
			t.Fatal(err)
		}
	})

	made := s.next(t, "the folder of root made at the place")
	if made.Error != "" {
		t.Fatalf("the watch refused the place for the folder of root: %+v", made)
	}
	logged := false
	for end := fast.Now().Add(onFast(helperWithin)); !logged && fast.Now().Before(end); fast.Sleep(onFast(pollStep)) {
		got, _ := os.ReadFile(s.log)
		logged = strings.Contains(string(got), "the folder of-root is not watched")
	}
	if !logged {
		got, _ := os.ReadFile(s.log)
		t.Fatalf("the log of the helper tells nothing of the folder of root within %v:\n%s", helperWithin, got)
	}
	asRoot(t, "root writes into its folder at the place", func() {
		if err := os.WriteFile(filepath.Join(s.place, "of-root", "r.txt"), []byte("r"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	if got := s.told(); len(got) != 0 {
		t.Fatalf("a write in the folder of root is told of: %+v", got)
	}
	writePlace(t, s.place, "b.txt", "b")
	if ev := s.next(t, "a write beside the folder of root"); ev.Root != s.place || ev.Error != "" {
		t.Fatalf("the watch told %+v", ev)
	}
}
