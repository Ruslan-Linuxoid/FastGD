package mountcommands

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/linkedfolders"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
)

type fakeBinder struct {
	mu     sync.Mutex
	rows   []linkedfolders.Listed
	refuse error
	places string

	atChange []rootfiles.Place
	atList   [][]rootfiles.Place

	bindAtList int
	steps      []string

	begunAtChange []rootfiles.Switch

	heard chan struct{}

	calledOff chan error
}

func (b *fakeBinder) Add(ctx context.Context, path, target string, mode folderlist.Mode,
	sealed bool) (linkedfolders.Added, error) {
	return linkedfolders.AddedBound, b.change(ctx, func() {
		b.rows = append(b.rows, linkedfolders.Listed{Row: folderlist.Row{Target: target, Mode: mode, Sealed: sealed},
			Path: path})
	})
}

func (b *fakeBinder) Remove(ctx context.Context, target string) error {
	if b.calledOff != nil {
		<-ctx.Done()
		b.calledOff <- ctx.Err()
		return ctx.Err()
	}
	return b.change(ctx, func() {
		b.rows = slices.DeleteFunc(b.rows, func(r linkedfolders.Listed) bool { return r.Target == target })
	})
}

func (b *fakeBinder) List(context.Context) ([]linkedfolders.Listed, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.heard != nil {
		select {
		case b.heard <- struct{}{}:
		default:
		}
	}
	b.atList = append(b.atList, readPlaces(b.places))
	for i := range b.rows {
		if n := len(b.atList) - 2; b.rows[i].ToStream && n >= 0 && n < len(b.steps) {
			b.rows[i].Step = b.steps[n]
		}
		if len(b.atList) == b.bindAtList {
			b.rows[i].ToStream, b.rows[i].Step = false, ""
		}
	}
	return slices.Clone(b.rows), nil
}

func (b *fakeBinder) SetMode(ctx context.Context, target string, mode folderlist.Mode) (string, error) {
	return "the mode is " + mode.Name(), b.change(ctx, func() {
		for i := range b.rows {
			if b.rows[i].Target == target {
				b.rows[i].Mode, b.rows[i].ToStream = mode, mode == folderlist.Stream && b.bindAtList > 0
			}
		}
	})
}

func (b *fakeBinder) SetSealed(ctx context.Context, _ string, _ bool) error {
	return b.change(ctx, func() {})
}

func (b *fakeBinder) SetDriveSealed(bool) error { return b.change(context.Background(), func() {}) }

func (b *fakeBinder) change(ctx context.Context, do func()) error {
	if b.heard != nil {
		select {
		case <-b.heard:
		default:
		}
		select {
		case <-b.heard:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.atChange, b.begunAtChange = readPlaces(b.places), begunIn(b.places)
	if b.refuse != nil {
		return b.refuse
	}
	do()
	return nil
}

func served(t *testing.T, b *fakeBinder) (c Client, place string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c = Client{CacheDir: dir, Places: filepath.Join(dir, "root", "places.json")}
	b.places = c.Places
	stop, err := Serve(Socket(dir), fakeSync{}, b, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return c, filepath.Join(dir, "place")
}

func readPlaces(path string) []rootfiles.Place {
	var list []rootfiles.Place
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &list)
	}
	return list
}

func begunIn(places string) []rootfiles.Switch {
	var list []rootfiles.Switch
	if data, err := os.ReadFile(filepath.Join(filepath.Dir(places), "switches.json")); err == nil {
		_ = json.Unmarshal(data, &list)
	}
	return list
}

func approved(c Client) []rootfiles.Place { return readPlaces(c.Places) }

func (b *fakeBinder) seen() (atChange []rootfiles.Place, atList [][]rootfiles.Place) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.atChange, b.atList
}

func TestAnAddedPlaceIsApprovedBeforeTheDaemonTakesIt(t *testing.T) {
	t.Parallel()
	b := &fakeBinder{}
	c, place := served(t, b)
	want := []rootfiles.Place{{Target: place, Mode: folderlist.Download}}
	var out bytes.Buffer
	if err := c.Change(Ask{Op: OpAdd, Path: "Docs", Target: place, Mode: "download", Sealed: true}, &out); err != nil {
		t.Fatal(err)
	}
	if atAdd, _ := b.seen(); !slices.Equal(atAdd, want) || !slices.Equal(approved(c), want) {
		t.Errorf("the places were %v when the daemon took the place and are %v, want %v", atAdd, approved(c), want)
	}
	if out.String() != string(linkedfolders.AddedBound)+"\n" {
		t.Errorf("the command printed %q", out.String())
	}
	rows, err := c.List()
	wantRow := linkedfolders.Listed{Row: folderlist.Row{Target: place, Mode: folderlist.Download, Sealed: true},
		Path: "Docs"}
	if err != nil || len(rows) != 1 || rows[0] != wantRow {
		t.Errorf("the list is %+v: %v", rows, err)
	}
}

func TestAPlaceTheDaemonRefusesKeepsNoNewApproval(t *testing.T) {
	t.Parallel()
	b := &fakeBinder{refuse: errors.New("the helper refuses the place")}
	c, place := served(t, b)
	err := c.Change(Ask{Op: OpAdd, Path: "Docs", Target: place}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "the daemon answered: the helper refuses the place") {
		t.Fatalf("a refused add gave %v", err)
	}
	if got := approved(c); len(got) != 0 {
		t.Errorf("a refused place stays approved: %v", got)
	}
	had := rootfiles.Place{Target: place, Mode: folderlist.Backup}
	if _, err := rootfiles.ApprovePlace(c.Places, had); err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	b.rows = []linkedfolders.Listed{{Row: folderlist.Row{Target: place, Mode: folderlist.Backup}}}
	b.mu.Unlock()
	for _, req := range []Ask{{Op: OpAdd, Path: "Docs", Target: place, Mode: "backup"},
		{Op: OpMode, Target: place, Mode: "mirror"}} {
		if err := c.Change(req, &bytes.Buffer{}); err == nil {
			t.Fatalf("a refused %s passed", req.Op)
		}
		if got := approved(c); !slices.Equal(got, []rootfiles.Place{had}) {
			t.Errorf("after a refused %s the places are %v, want %v", req.Op, got, had)
		}
		if got := begunIn(c.Places); len(got) != 0 {
			t.Errorf("after a refused %s the journal keeps %+v", req.Op, got)
		}
	}
}

func TestTheModeOfAPlaceOffTheListApprovesNothing(t *testing.T) {
	t.Parallel()
	c, place := served(t, &fakeBinder{})
	err := c.Change(Ask{Op: OpMode, Target: place, Mode: "backup"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "is not in the list") || len(approved(c)) != 0 {
		t.Errorf("a place off the list gave %v and the places %v", err, approved(c))
	}
}

func TestARemovedPlaceLosesItsApprovals(t *testing.T) {
	t.Parallel()
	b := &fakeBinder{}
	c, place := served(t, b)
	if err := c.Change(Ask{Op: OpAdd, Path: "Docs", Target: place, Mode: "backup"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := rootfiles.BeginSwitch(c.Places, rootfiles.Switch{Target: place}); err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	b.refuse = errors.New("the place is busy")
	b.mu.Unlock()
	err := c.Change(Ask{Op: OpRemove, Target: place}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "the place is busy") {
		t.Fatalf("a refused removal gave %v", err)
	}
	if got := approved(c); len(got) != 0 || len(begunIn(c.Places)) != 0 {
		t.Errorf("a removed place stays approved, %v, or its change of mode begun, %+v", got, begunIn(c.Places))
	}
}

func TestTheServerTurnsAwayWhatItDoesNotTake(t *testing.T) {
	t.Parallel()
	log := slog.New(slog.DiscardHandler)
	const anew = "the files go to Drive anew in the background, and status tells how many are left"
	for body, want := range map[string]string{
		`{"op":"format"}`:              `error unknown mount command "format"`,
		`{"op":"add","mode":"copy"}`:   `error unknown mode "copy"`,
		`{"op":"mode","mode":"copy"}`:  `error unknown mode "copy"`,
		`{"op":"seal","target":"/p"}`:  "ok sealed: " + anew,
		`{"op":"unseal","drive":true}`: "ok unsealed My Drive: " + anew,
		`not json`:                     "error invalid character 'o' in literal null (expecting 'u')",
	} {
		if got := answerMount(t.Context(), &fakeBinder{}, body, log); got != want {
			t.Errorf("%s is answered %q, want %q", body, got, want)
		}
	}
	if got := answerMount(t.Context(), nil, `{"op":"list"}`, log); got != "error the daemon keeps no bindings" {
		t.Errorf("a daemon without bindings answers %q", got)
	}
}
