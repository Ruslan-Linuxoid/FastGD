//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/modeswitch"
)

func TestAMirrorEmptiedBesideAFileOfTheHelperIsBoundAtTheStart(t *testing.T) {
	e, docs, d, place := emptiedMirror(t)

	temp := filepath.Join(place, ".fastgd-ABCDEFGH2345")
	writePlace(t, place, filepath.Base(temp), "a")
	editRow(t, d, place, func(r *folderlist.Row) { r.Step, r.ToStream = modeswitch.StepEmptying, true })
	beginBehind(t, d, place, folderlist.Mirror)
	d.start()
	waitChangeToStreamEnded(t, d, place)
	requireChangeEnded(t, e, d, docs, place, "mirror", "stream")
}

func TestAFileOfTheOwnerNamedAsTheHelpersGoesToDriveOnTheWayToTheStream(t *testing.T) {
	e, docs, d, place := emptiedMirror(t)
	writePlace(t, place, ".fastgd-notes.txt", "notes")
	editRow(t, d, place, func(r *folderlist.Row) { r.Step, r.ToStream = modeswitch.StepEmptying, true })
	beginBehind(t, d, place, folderlist.Mirror)
	d.start()
	waitChangeToStreamEnded(t, d, place)
	if !holds(e, docs, ".fastgd-notes.txt", "notes") {
		t.Fatal("the file of the owner is not in Drive")
	}
	if got, err := os.ReadFile(filepath.Join(place, ".fastgd-notes.txt")); err != nil || string(got) != "notes" {
		t.Fatalf("the file of the owner reads %q at the stream: %v", got, err)
	}
}

func emptiedMirror(t *testing.T) (*emu, string, *daemon, string) {
	t.Helper()
	e := startEmu(t)
	docs := workDocs(e)
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, nil)
	d.mustMount("add", "--mode", "mirror", "My Drive/Work/Docs", place)
	waitPlace(t, place, "a.txt", "a")
	writePlace(t, place, "m.txt", "made at the place")
	waitFor(t, "the file made at the place in Drive", func() bool { return holds(e, docs, "m.txt", "made at the place") })
	d.stop()
	entries, err := os.ReadDir(place)
	if err != nil {
		t.Fatal(err)
	}
	for _, en := range entries {
		if err := os.RemoveAll(filepath.Join(place, en.Name())); err != nil {
			t.Fatal(err)
		}
	}
	return e, docs, d, place
}
