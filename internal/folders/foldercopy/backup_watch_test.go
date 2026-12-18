package foldercopy

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

func TestAChangeOfABackupIsWalkedOnceAPassWentThroughAfterIt(t *testing.T) {
	t.Parallel()
	list := folderlist.Open(t.TempDir(), "", false, slog.New(slog.DiscardHandler))
	m := New(list, nil, nil, nil)
	const target = "/srv/place"
	if !m.BackupDue(target) {
		t.Fatal("a place never walked is not due")
	}

	m.BackupOnce(context.Background(), sealsOf{}, folderlist.Row{Mode: folderlist.Backup, Target: target}, nil)
	if m.BackupDue(target) {
		t.Fatal("a place with no change told is due right after a pass")
	}
	before := time.Now()
	m.BackupChanged(roothelper.WatchEvent{Root: target})
	m.BackupOnce(context.Background(), sealsOf{}, folderlist.Row{Mode: folderlist.Backup, Target: target}, nil)
	if !m.BackupDue(target) {
		t.Fatal("a change is lost to a pass that did not take the place")
	}
	m.walkedAt(target, time.Now(), false)
	if !m.BackupDue(target) {
		t.Fatal("a change is lost to a pass cut short")
	}
	m.walkedAt(target, before, true)
	if !m.BackupDue(target) {
		t.Fatal("a change is lost to a pass that began before it")
	}
	m.walkedAt(target, time.Now(), true)
	if m.BackupDue(target) {
		t.Error("a change walked through keeps the place due")
	}
}

func TestSettleTakesInTheChangesOfThePlaces(t *testing.T) {
	t.Parallel()
	list := folderlist.Open(t.TempDir(), "", false, slog.New(slog.DiscardHandler))
	m := New(list, nil, nil, nil)
	m.walkedAt("/a", time.Now(), true)
	m.walkedAt("/b", time.Now(), true)
	events := make(chan roothelper.WatchEvent, 2)
	events <- roothelper.WatchEvent{Root: "/a"}
	events <- roothelper.WatchEvent{Root: "/b", Error: "too many folders"}
	if !m.Settle(context.Background(), events) {
		t.Fatal("Settle reports its ctx ended")
	}
	if !m.BackupDue("/a") || !m.BackupDue("/b") {
		t.Error("a change told is not due")
	}
	if m.copyTold["/b\x00watch"] == "" {
		t.Error("a watch that cannot take the place is not logged")
	}
	if m.backups.again["/b"].IsZero() {
		t.Error("a place the watch cannot take goes to the watcher again at once")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if m.Settle(ctx, nil) {
		t.Error("Settle reports no end of its ctx")
	}
}

type setsOf struct {
	sets *[][]roothelper.WatchRoot
	err  error
}

func (w setsOf) Set(roots []roothelper.WatchRoot) error {
	*w.sets = append(*w.sets, roots)
	return w.err
}

func (setsOf) Events() <-chan roothelper.WatchEvent { return nil }

func TestTheWatcherIsGivenThePlacesOfTheBackups(t *testing.T) {
	t.Parallel()
	list := folderlist.Open(t.TempDir(), "", false, slog.New(slog.DiscardHandler))
	for _, r := range []folderlist.Row{
		{Mode: folderlist.Backup, Folder: "f", Target: "/b", State: folderlist.Bound},
		{Mode: folderlist.Download, Folder: "f", Target: "/d", State: folderlist.Bound},
	} {
		if err := list.Append(r); err != nil {
			t.Fatal(err)
		}
	}
	var sets [][]roothelper.WatchRoot
	refused := New(list, nil, setsOf{sets: &sets, err: errors.New("no")}, nil)
	refused.Mounted(sealsOf{})
	refused.WatchBackups()
	refused.WatchBackups()
	if len(sets) != 2 || refused.copyTold["\x00watch"] == "" {
		t.Fatalf("a refused watcher is given %v, logged %v", sets, refused.copyTold)
	}
	sets = nil
	m := New(list, nil, setsOf{sets: &sets}, nil)
	m.Mounted(sealsOf{})
	m.WatchBackups()
	m.WatchBackups()
	if len(sets) != 1 || len(sets[0]) != 1 || sets[0][0].Root != "/b" {
		t.Errorf("the watcher is given %v, want the place of the backup once", sets)
	}
}
