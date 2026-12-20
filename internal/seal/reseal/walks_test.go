package reseal

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi/drivelink"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator/inprocess"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

const walkKey = "fastgdSealWalk"

const pollEvery = time.Second

type half struct {
	emu   *driveemulator.Emulator
	clock *clock.Fake
	vault string
	file  string
}

func halfWalked(ago time.Duration) *half {
	h := &half{emu: driveemulator.New(), clock: clock.NewFake(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))}
	h.vault = h.emu.Mkdir(h.emu.Root(), "Vault")
	h.file = h.emu.WriteFile(h.vault, "a.txt", []byte("left open"))
	h.emu.Update(h.vault, func(f *driveemulator.File) {
		f.AppProperties = map[string]string{"fastgdSealFolder": "1",
			walkKey: "A " + strconv.FormatInt(h.clock.Now().Add(-ago).Unix(), 10)}
	})
	return h
}

func (h *half) walkOf() string {
	f, _ := h.emu.Get(h.vault)
	return f.AppProperties[walkKey]
}

type vaultSeals struct{ vault string }

func (s vaultSeals) Marked() []string            { return []string{s.vault} }
func (vaultSeals) Switching() []string           { return nil }
func (s vaultSeals) SealedBy(stored.Item) string { return s.vault }
func (vaultSeals) Sends(it stored.Item) bool     { return it.Kind == drivekinds.KindFile }
func (vaultSeals) Keyed() bool                   { return true }

type machineOn struct {
	walks *Walks
	queue *actionqueue.Queue
	seals vaultSeals
	took  []string
}

func newMachine(t *testing.T, h *half) *machineOn {
	t.Helper()
	store := storeOver(t)
	if _, err := KeepMachine(store); err != nil {
		t.Fatal(err)
	}
	if err := store.PutItems([]stored.Item{
		{ID: h.vault, Parent: h.emu.Root(), Name: "Vault", Kind: drivekinds.KindDir, SealedFolder: true},
		{ID: h.file, Parent: h.vault, Name: "a.txt", Kind: drivekinds.KindFile},
	}); err != nil {
		t.Fatal(err)
	}
	limits := drivelink.DefaultLimits()
	limits.PerSecond = 1e6
	drive, err := driveapi.New(context.Background(), driveapi.Options{BaseURL: "http://emulator", Limits: limits,
		HTTPClient: &http.Client{Transport: inprocess.Transport(h.emu)}})
	if err != nil {
		t.Fatal(err)
	}
	queue := actionqueue.New()
	return &machineOn{walks: NewWalks(store, drive, queue, h.clock, slog.New(slog.DiscardHandler), pollEvery),
		queue: queue, seals: vaultSeals{vault: h.vault}}
}

func (m *machineOn) poll() {
	m.walks.ClaimLeft(context.Background(), m.seals, func(_ context.Context, id string) error {
		m.took = append(m.took, id)
		return nil
	})
}

func pollFor(h *half, d time.Duration, machines ...*machineOn) {
	for range int(d / pollEvery) {
		h.clock.Advance(pollEvery)
		for _, m := range machines {
			m.poll()
		}
	}
}

func TestAFolderLeftHalfWalkedIsTakenUp(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		h := halfWalked(time.Hour)
		m := newMachine(t, h)
		pollFor(h, time.Minute, m)
		if mark := h.walkOf(); strings.HasPrefix(mark, "A ") || mark == "" {
			t.Fatalf("the folder carries the mark %q; want the mark of this machine", mark)
		}
		if !slices.Equal(m.took, []string{h.vault}) {
			t.Fatalf("the claims took up %v; want the folder left half walked", m.took)
		}
	})
}

func TestAFolderAnotherMachineWalksIsLeftToIt(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		h := halfWalked(0)
		m := newMachine(t, h)
		pollFor(h, time.Minute, m)
		if mark := h.walkOf(); !strings.HasPrefix(mark, "A ") {
			t.Fatalf("the folder walked by A carries the mark %q", mark)
		}
		if len(m.took) != 0 || !m.walks.OthersWalk(context.Background(), h.vault) {
			t.Fatalf("this machine took up %v of a folder another machine walks", m.took)
		}
	})
}

func TestTwoMachinesClaimingAFolderAtOnceWalkItOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		h := halfWalked(time.Hour)
		one, other := newMachine(t, h), newMachine(t, h)
		pollFor(h, time.Minute, one, other)
		if n := len(one.took) + len(other.took); n != 1 {
			t.Fatalf("the machines took up the folder %d times, want once", n)
		}
	})
}

func TestAClaimWhoseMarkIsWrittenOverLeavesTheFolder(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		h := halfWalked(time.Hour)
		m := newMachine(t, h)
		for i := 0; strings.HasPrefix(h.walkOf(), "A "); i++ {
			if i > 60 {
				t.Fatal("scenario not built: this machine wrote no claim")
			}
			pollFor(h, pollEvery, m)
		}
		other := "C " + strconv.FormatInt(h.clock.Now().Unix(), 10)
		h.emu.Update(h.vault, func(f *driveemulator.File) { f.AppProperties[walkKey] = other })
		pollFor(h, time.Minute, m)
		if len(m.took) != 0 {
			t.Fatalf("this machine took up %v, a folder whose claim another machine wrote over", m.took)
		}
	})
}

func TestTheMarkOfAWalkGoesOffAtItsEnd(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		h := halfWalked(time.Hour)
		h.emu.Update(h.vault, func(f *driveemulator.File) { delete(f.AppProperties, walkKey) })
		m := newMachine(t, h)
		ctx := context.Background()
		m.walks.Renew(ctx, []string{h.vault})
		if h.walkOf() == "" {
			t.Fatal("scenario not built: the walk wrote no mark")
		}
		m.walks.Done(ctx, []string{h.vault}, nil)
		f, _ := h.emu.Get(h.vault)
		if mark := f.AppProperties[walkKey]; mark != "" || f.AppProperties["fastgdSealFolder"] != "1" {
			t.Fatalf("after the walk the folder carries the mark of a walk %q, the mark to seal %q",
				mark, f.AppProperties["fastgdSealFolder"])
		}
	})
}

func TestTheMarkOfAWalkWaitsForTheActionsOfItsFolder(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		h := halfWalked(time.Hour)
		h.emu.Update(h.vault, func(f *driveemulator.File) { delete(f.AppProperties, walkKey) })
		m := newMachine(t, h)
		ctx := context.Background()
		held, err := m.queue.Acquire(ctx, true, actionqueue.SealMark, actionqueue.Subtree(h.emu.Root()))
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			m.walks.Renew(ctx, []string{h.vault})
		}()
		synctest.Wait()
		if mark := h.walkOf(); mark != "" {
			t.Fatalf("the mark of a walk %q went while a change of the mark of the root went on", mark)
		}
		held.Done()
		<-done
		if h.walkOf() == "" {
			t.Fatal("the walk wrote no mark once the change of the root was done")
		}
	})
}

func TestAMachineWithoutItsIDWritesNoMark(t *testing.T) {
	t.Parallel()
	h := halfWalked(walkRenew)
	m := newMachine(t, h)
	var log bytes.Buffer
	m.walks.log = slog.New(slog.NewTextHandler(&log, nil))
	if err := m.walks.store.Close(); err != nil {
		t.Fatal(err)
	}
	was := h.walkOf()
	m.walks.Renew(context.Background(), []string{h.vault})
	if h.walkOf() != was || !strings.Contains(log.String(), "read the id of this machine") {
		t.Fatalf("the mark of the walk is %q, was %q; the log:\n%s", h.walkOf(), was, log.String())
	}
}
