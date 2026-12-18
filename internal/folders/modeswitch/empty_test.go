package modeswitch

import (
	"log/slog"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/foldercopy"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type pacedSteps struct {
	foldercopy.StepTaker

	pace, took chan struct{}
}

func (s pacedSteps) Step(roothelper.CopyStep) (string, error) {
	if _, open := <-s.pace; open {
		s.took <- struct{}{}
	}
	return "", nil
}

func TestAnotherModeDoesNotWaitForAPlaceToEmpty(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		a := folderlist.Row{Target: filepath.Join(dir, "a"), Mode: folderlist.Backup, State: folderlist.Bound,
			ToStream: true, Step: StepEmptying}
		if err := folderlist.Save(dir, []folderlist.Row{a}); err != nil {
			t.Fatal(err)
		}
		l := folderlist.Open(dir, filepath.Join(dir, "mnt"), true, slog.New(slog.DiscardHandler))
		steps := pacedSteps{pace: make(chan struct{}), took: make(chan struct{})}
		q := actionqueue.New()
		m := New(l, foldercopy.New(l, steps, nil, nil), nil, q, nil, nil)
		held, err := q.Acquire(t.Context(), false, actionqueue.ToStream, actionqueue.Place(a.Target))
		if err != nil {
			t.Fatal(err)
		}
		defer held.Done()
		entries := make([]roothelper.LocalEntry, 50)
		for i := range entries {
			entries[i] = roothelper.LocalEntry{Rel: strconv.Itoa(i), Dir: true}
		}
		emptied := make(chan struct{})
		go func() {
			defer close(emptied)
			m.takeAllOff(a, "src", entries, func(roothelper.LocalEntry) (bool, string) { return true, "" },
				func() error { return held.Yield(t.Context()) })
		}()
		other := make(chan error, 1)
		go func() {
			t2, err := q.Acquire(t.Context(), true, actionqueue.MountChange, actionqueue.Place(filepath.Join(dir, "b")))
			if err == nil {
				t2.Done()
			}
			other <- err
		}()

		stood := time.Now().Add(10 * time.Second)
		for q.Waiting() == 0 {
			if time.Now().After(stood) {
				t.Fatal("the change of another folder never stood in the queue")
			}
			runtime.Gosched()
		}
		steps.pace <- struct{}{}
		<-steps.took
		select {
		case err := <-other:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the change of another folder waits for the place to empty")
		}
		close(steps.pace)
		<-emptied
	})
}
