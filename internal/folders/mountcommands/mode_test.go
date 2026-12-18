package mountcommands

import (
	"bytes"
	"errors"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/linkedfolders"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/modeswitch"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
)

func TestARefusedChangeOfModeLeavesTheOneUnderWay(t *testing.T) {
	t.Parallel()
	b := &fakeBinder{refuse: errors.New("the place is busy")}
	c, place := served(t, b)
	b.rows = []linkedfolders.Listed{{Row: folderlist.Row{Target: place, Mode: folderlist.Backup, ToStream: true}}}
	under := rootfiles.Switch{Target: place, From: folderlist.Backup, To: folderlist.Stream}
	if _, _, err := rootfiles.BeginSwitch(c.Places, under); err != nil {
		t.Fatal(err)
	}
	if err := c.Change(Ask{Op: OpMode, Target: place, Mode: "mirror"}, &bytes.Buffer{}); err == nil {
		t.Fatal("a refused change of mode passed")
	}
	b.mu.Lock()
	atChange := b.begunAtChange
	b.mu.Unlock()
	told := rootfiles.Switch{Target: place, From: folderlist.Backup, To: folderlist.Mirror}
	if !slices.Equal(atChange, []rootfiles.Switch{told}) {
		t.Errorf("the journal held %+v when the daemon was told, want %+v", atChange, told)
	}
	if got := begunIn(c.Places); !slices.Equal(got, []rootfiles.Switch{under}) || len(approved(c)) != 0 {
		t.Errorf("after the refusal the journal keeps %+v and the places are %v, want %+v and none", got,
			approved(c), under)
	}
}

func silent(t *testing.T, wait time.Duration) (c Client, place string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", Socket(dir))
	if err != nil {
		t.Fatal(err)
	}
	var held []net.Conn
	var mu sync.Mutex
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			held = append(held, conn)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		ln.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, conn := range held {
			conn.Close()
		}
	})
	return Client{CacheDir: dir, Places: filepath.Join(dir, "root", "places.json"), Wait: wait},
		filepath.Join(dir, "place")
}

func TestADaemonThatStaysSilentFailsTheCommand(t *testing.T) {
	t.Parallel()
	c, place := silent(t, 50*time.Millisecond)
	for _, req := range []Ask{{Op: OpList}, {Op: OpMode, Target: place, Mode: "mirror"},
		{Op: OpAdd, Path: "Docs", Target: place}, {Op: OpRemove, Target: place}} {
		var err error
		if req.Op == OpList {
			_, err = c.List()
		} else {
			err = c.Change(req, &bytes.Buffer{})
		}
		if !errors.Is(err, ErrNoAnswer) || !strings.Contains(err.Error(), "the daemon does not answer") {
			t.Errorf("mount %s to a silent daemon gave %v", req.Op, err)
		}
	}
}

func TestAChangeOfModeWithNoAnswerStaysBegun(t *testing.T) {
	t.Parallel()
	b := &fakeBinder{bindAtList: 100}
	c, place := served(t, b)
	if err := c.Change(Ask{Op: OpAdd, Path: "Docs", Target: place, Mode: "backup"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	quiet, _ := silent(t, 50*time.Millisecond)

	rows, err := c.List()
	if err != nil {
		t.Fatal(err)
	}
	quiet.Places = c.Places
	began, err := quiet.begin(rows[0], folderlist.Stream)
	if err != nil {
		t.Fatal(err)
	}
	err = quiet.take(Ask{Op: OpMode, Target: place, Mode: "stream"}, began, &bytes.Buffer{})
	if !errors.Is(err, ErrNoAnswer) {
		t.Fatalf("a change of mode with no answer gave %v", err)
	}
	want := []rootfiles.Switch{{Target: place, From: folderlist.Backup, To: folderlist.Stream}}
	both := []rootfiles.Place{{Target: place, Mode: folderlist.Backup}, {Target: place}}
	if !slices.Equal(begunIn(c.Places), want) || !slices.Equal(approved(c), both) {
		t.Errorf("the journal keeps %+v and the places are %v, want %+v and %v", begunIn(c.Places), approved(c),
			want, both)
	}
}

func TestAChangedModeIsApprovedAndBegunBeforeTheDaemonTakesIt(t *testing.T) {
	t.Parallel()
	b := &fakeBinder{}
	c, place := served(t, b)
	if err := c.Change(Ask{Op: OpAdd, Path: "Docs", Target: place, Mode: "download"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := c.Change(Ask{Op: OpMode, Target: place, Mode: "mirror"}, &out); err != nil {
		t.Fatal(err)
	}
	both := []rootfiles.Place{{Target: place, Mode: folderlist.Download}, {Target: place, Mode: folderlist.Mirror}}
	begun := []rootfiles.Switch{{Target: place, From: folderlist.Download, To: folderlist.Mirror}}
	b.mu.Lock()
	atChange, begunAtChange := b.atChange, b.begunAtChange
	b.mu.Unlock()
	if !slices.Equal(atChange, both) || !slices.Equal(begunAtChange, begun) {
		t.Errorf("when the daemon took the mode the places were %v and the journal held %+v, want %v and %+v",
			atChange, begunAtChange, both, begun)
	}
	if got := approved(c); !slices.Equal(got, both) || out.String() != "the mode is mirror\n" {
		t.Errorf("after the change the places are %v and the command printed %q", got, out.String())
	}
}

func TestAModeUnknownOrHadAlreadyBeginsNoChange(t *testing.T) {
	t.Parallel()
	c, place := served(t, &fakeBinder{})
	if err := c.Change(Ask{Op: OpAdd, Path: "Docs", Target: place, Mode: "mirror"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	had := approved(c)
	var out bytes.Buffer
	if err := c.Change(Ask{Op: OpMode, Target: place, Mode: "torrent"}, &out); err == nil ||
		!strings.Contains(err.Error(), `unknown mode "torrent"`) || !slices.Equal(approved(c), had) {
		t.Errorf("an unknown mode gave %v and the places %v", err, approved(c))
	}
	if err := c.Change(Ask{Op: OpMode, Target: place, Mode: "mirror"}, &out); err != nil || len(begunIn(c.Places)) != 0 {
		t.Errorf("the mode the place has gave %v and the journal %+v", err, begunIn(c.Places))
	}
}

func TestACopyTurnedStreamIsWaitedForStepByStep(t *testing.T) {
	t.Parallel()

	b := &fakeBinder{bindAtList: 5, steps: []string{modeswitch.StepSending, modeswitch.StepSending,
		modeswitch.StepEmptying}}
	c, place := served(t, b)
	if err := c.Change(Ask{Op: OpAdd, Path: "Docs", Target: place, Mode: "download"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := c.Change(Ask{Op: OpMode, Target: place, Mode: "stream"}, &out); err != nil {
		t.Fatal(err)
	}
	both := []rootfiles.Place{{Target: place, Mode: folderlist.Download}, {Target: place}}
	_, atList := b.seen()
	if len(atList) != 5 || slices.ContainsFunc(atList[1:], func(at []rootfiles.Place) bool {
		return !slices.Equal(at, both)
	}) {
		t.Errorf("while the place emptied the places were %v, want %v from the second read on", atList, both)
	}
	if !strings.HasSuffix(out.String(), "the switch going\nsending\nemptying\nbound\n") {
		t.Errorf("the command printed %q", out.String())
	}
}
