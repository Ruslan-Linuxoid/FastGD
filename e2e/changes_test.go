//go:build e2e

package e2e

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

const waitWithin = 3 * time.Minute

const pollStep = 20 * time.Millisecond

const changeWithin = 20 * time.Second

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	waitForWithin(t, what, waitWithin, cond)
}

func waitForWithin(t *testing.T, what string, within time.Duration, cond func() bool) {
	t.Helper()
	deadline := fast.Now().Add(onFast(within))
	told := false
	for !cond() {

		if !told {
			t.Logf("waits for %s", what)
			told = true
		}
		if fast.Now().After(deadline) {
			t.Fatalf("%s: not within %v", what, within)
		}
		fast.Sleep(onFast(pollStep))
	}
}

func TestChangesInDriveReachTheMount(t *testing.T) {
	e := startEmu(t)
	docs := e.Mkdir(e.Root(), "Docs")
	edited := e.WriteFile(docs, "edited.txt", []byte("old"))
	renamed := e.WriteFile(docs, "old-name.txt", []byte("r"))
	trashed := e.WriteFile(docs, "trashed.txt", []byte("t"))
	restored := e.Put(driveemulator.File{Name: "restored.txt", MimeType: "text/plain", Parents: []string{docs},
		Trashed: true})
	d := newDaemon(t, e)
	d.start()

	if got, err := os.ReadFile(d.path("Docs/edited.txt")); err != nil || string(got) != "old" {
		t.Fatalf("edited.txt before: %q, %v", got, err)
	}
	dirNames(t, d.path("Docs"))

	e.Update(edited, func(f *driveemulator.File) { f.Content = []byte("new and longer") })
	e.Update(renamed, func(f *driveemulator.File) { f.Name = "new-name.txt" })
	e.Update(trashed, func(f *driveemulator.File) { f.Trashed = true })
	e.Update(restored, func(f *driveemulator.File) { f.Trashed = false })
	e.WriteFile(docs, "new.txt", []byte("n"))

	want := []string{"edited.txt", "new-name.txt", "new.txt", "restored.txt"}
	waitForWithin(t, "the listing follows Drive", changeWithin, func() bool {
		return slices.Equal(dirNames(t, d.path("Docs")),
			want)
	})
	waitForWithin(t, "stat follows Drive", changeWithin, func() bool {
		fi, err := os.Stat(d.path("Docs/edited.txt"))
		return err == nil && fi.Size() == int64(len("new and longer"))
	})
	if got, err := os.ReadFile(d.path("Docs/edited.txt")); err != nil || string(got) != "new and longer" {
		t.Fatalf("edited.txt after: %q, %v", got, err)
	}
	if _, err := os.Stat(d.path("Docs/old-name.txt")); !os.IsNotExist(err) {
		t.Fatalf("old name after the rename: %v", err)
	}
}

func TestRestartCatchesUpAtOnce(t *testing.T) {
	e := startEmu(t)
	f := e.WriteFile(e.Root(), "before.txt", []byte("x"))
	d := newDaemon(t, e)
	d.env = append(d.env, "FASTGD_POLL_EVERY="+(10*time.Minute).String())
	d.start()
	d.stop()
	e.Update(f, func(f *driveemulator.File) { f.Name = "while-down.txt" })
	d.start()
	waitForWithin(t, "the change made while down", time.Minute, func() bool {
		return slices.Equal(dirNames(t, d.myDrive()), []string{"while-down.txt"})
	})
}

func TestChangedContentDropsCachedPages(t *testing.T) {
	e := startEmu(t)
	f := e.WriteFile(e.Root(), "f.txt", []byte("version one"))
	d := newDaemon(t, e)
	d.start()
	if got, err := os.ReadFile(d.path("f.txt")); err != nil || string(got) != "version one" {
		t.Fatalf("before: %q, %v", got, err)
	}
	old, _ := e.Get(f)
	e.Update(f, func(f *driveemulator.File) {
		f.Content = []byte("version two")
		f.Modified = old.Modified
	})
	waitForWithin(t, "the new bytes", changeWithin, func() bool {
		got, err := os.ReadFile(d.path("f.txt"))
		return err == nil && string(got) == "version two"
	})
}
