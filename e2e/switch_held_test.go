//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/modeswitch"
)

func heldLink(t *testing.T, place string) string {
	t.Helper()
	p := filepath.Join(place, "to-etc")
	if err := os.Symlink("/etc", p); err != nil {
		t.Fatal(err)
	}
	return chownPlaced(t, p)
}

func heldOfRoot(t *testing.T, place string) string {
	t.Helper()
	asRoot(t, "root leaves a file at the place", func() {
		if err := os.WriteFile(filepath.Join(place, "of-root.txt"), []byte("root"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	return "of-root.txt"
}

func heldService(t *testing.T, place string) string {
	t.Helper()
	p := filepath.Join(place, ".DS_Store")
	if err := os.WriteFile(p, []byte("finder"), 0o644); err != nil {
		t.Fatal(err)
	}
	return chownPlaced(t, p)
}

func heldFifo(t *testing.T, place string) string {
	t.Helper()
	p := filepath.Join(place, "pipe")
	if err := syscall.Mkfifo(p, 0o644); err != nil {
		t.Fatal(err)
	}
	return chownPlaced(t, p)
}

func chownPlaced(t *testing.T, p string) string {
	t.Helper()
	if err := os.Lchown(p, testUID, testGID); err != nil {
		t.Fatal(err)
	}
	return filepath.Base(p)
}

func TestAMirrorEmptiedBesideALinkWaitsForIt(t *testing.T) { waitsForHeld(t, heldLink) }

func TestAMirrorEmptiedBesideAFileOfRootWaitsForIt(t *testing.T) { waitsForHeld(t, heldOfRoot) }

func TestAMirrorEmptiedBesideAServiceFileWaitsForIt(t *testing.T) { waitsForHeld(t, heldService) }

func TestAMirrorEmptiedBesideAFifoWaitsForIt(t *testing.T) { waitsForHeld(t, heldFifo) }

func waitsForHeld(t *testing.T, held func(t *testing.T, place string) string) {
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
	name := held(t, place)
	editRow(t, d, place, func(r *folderlist.Row) { r.Step, r.ToStream = modeswitch.StepEmptying, true })
	beginBehind(t, d, place, folderlist.Mirror)
	d.start()
	line := "the place holds what is not a file of the copy: it is bound once that is gone; it holds " + name +
		" and 1 items in all"
	waitFor(t, "the line of the item left", func() bool { return strings.Contains(d.out.String(), line) })
	if strings.Contains(d.out.String(), "as a disk not mounted shows it") {
		t.Fatalf("the log tells of a disk not mounted:\n%s", d.out)
	}
	if len(begunSwitches(t, d)) == 0 || bound(place) {
		t.Fatal("the change went on past the item left")
	}
	if err := os.Remove(filepath.Join(place, name)); err != nil {
		t.Fatal(err)
	}
	waitChangeToStreamEnded(t, d, place)
	requireChangeEnded(t, e, d, docs, place, "mirror", "stream")
	if n := strings.Count(d.out.String(), line); n != 1 {
		t.Fatalf("the line of the item left came %d times", n)
	}
}

func TestAChangeToTheStreamTellsOfTheLinkLeftEachTime(t *testing.T) {
	e := startEmu(t)
	docs := workDocs(e)
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, nil)
	d.mustMount("add", "--mode", "mirror", "My Drive/Work/Docs", place)
	waitPlace(t, place, "a.txt", "a")
	name := heldLink(t, place)
	line := "it holds " + name + " and 1 items in all"
	told := func(n int) func() bool { return func() bool { return strings.Count(d.out.String(), line) == n } }

	m := startMode(t, d, place, "stream")
	waitFor(t, "the line of the link left", m.unless(t, told(1)))
	d.mustMount("mode", place, "mirror")

	waitPlace(t, place, "a.txt", "a")
	m = startMode(t, d, place, "stream")
	waitFor(t, "the line of the link left told again", m.unless(t, told(2)))
	if bound(place) || !holds(e, docs, "a.txt", "a") {
		t.Fatalf("the place is bound: %v; Drive holds a.txt: %v", bound(place), holds(e, docs, "a.txt", "a"))
	}

	if strings.Contains(d.out.String(), "as a disk not mounted shows it") {
		t.Fatalf("the log tells of a disk not mounted:\n%s", d.out)
	}
	if err := os.Remove(filepath.Join(place, name)); err != nil {
		t.Fatal(err)
	}
	waitChangeToStreamEnded(t, d, place)
	if !holds(e, docs, "a.txt", "a") {
		t.Fatal("Drive lost a.txt on the way to the stream")
	}
}
