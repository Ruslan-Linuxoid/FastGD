//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
)

func startMirror(t *testing.T, d *daemon, folder, place string) {
	t.Helper()
	if out := d.mustMount("add", "--mode", "mirror", folder, place); !strings.Contains(out, "added") {
		t.Fatalf("mount add answered %q", out)
	}
	d.stop()
	d.start()
	if out := d.mustMount("list"); !strings.Contains(out, "mirror\tbound") {
		t.Fatalf("mount list shows %q, want a mirror", out)
	}
}

func waitPlace(t *testing.T, place, name, want string) {
	t.Helper()
	waitFor(t, name+" at the place holding "+want, func() bool {
		got, err := os.ReadFile(filepath.Join(place, name))
		if want == "" {
			return os.IsNotExist(err)
		}
		return err == nil && string(got) == want
	})
}

func waitTrashed(t *testing.T, e *emu, path ...string) {
	t.Helper()
	f, ok := e.ByPath(path...)
	if !ok {
		t.Fatalf("%s is not in Drive", strings.Join(path, "/"))
	}
	waitFor(t, strings.Join(path, "/")+" in the trash of Drive", func() bool {
		got, _ := e.Get(f.ID)
		return got.Trashed
	})
}

func TestAMirrorGoesBothWays(t *testing.T) {
	e := startEmu(t)
	mirror := e.Mkdir(e.Root(), "Mirror")
	a := e.WriteFile(mirror, "a.txt", []byte("a"))
	gone := e.WriteFile(mirror, "gone.txt", []byte("g"))
	e.WriteFile(mirror, "kept.txt", []byte("k"))
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, map[string]string{"local.txt": "l", "sub/b.txt": "b"})
	startMirror(t, d, "My Drive/Mirror", place)
	waitPlace(t, place, "a.txt", "a")
	waitPlace(t, place, "kept.txt", "k")
	waitBackedUp(t, e, mirror, "local.txt", "l")
	sub := waitFolderInDrive(t, e, "Mirror", "sub")
	waitBackedUp(t, e, sub.ID, "b.txt", "b")

	e.Update(a, func(f *driveemulator.File) { f.Content = []byte("a in Drive") })
	waitPlace(t, place, "a.txt", "a in Drive")
	writePlace(t, place, "local.txt", "l at the place")
	waitBackedUp(t, e, mirror, "local.txt", "l at the place")
	e.Update(gone, func(f *driveemulator.File) { f.Trashed = true })
	waitPlace(t, place, "gone.txt", "")
	if err := os.Remove(filepath.Join(place, "kept.txt")); err != nil {
		t.Fatal(err)
	}
	waitTrashed(t, e, "Mirror", "kept.txt")
	if !holds(e, mirror, "a.txt", "a in Drive") {
		t.Fatal("the change of Drive went back to Drive otherwise")
	}
}

func TestAMirrorMeetsTheChangesOfBothSides(t *testing.T) {
	e := startEmu(t)
	mirror := e.Mkdir(e.Root(), "Mirror")
	both := e.WriteFile(mirror, "both.txt", []byte("before"))
	inDrive := e.WriteFile(mirror, "drive.txt", []byte("before"))
	e.WriteFile(mirror, "place.txt", []byte("before"))
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, nil)
	startMirror(t, d, "My Drive/Mirror", place)
	for _, name := range []string{"both.txt", "drive.txt", "place.txt"} {
		waitPlace(t, place, name, "before")
	}
	d.stop()

	e.Update(both, func(f *driveemulator.File) { f.Content = []byte("both, in Drive") })
	e.Update(inDrive, func(f *driveemulator.File) { f.Content = []byte("in Drive") })
	writePlace(t, place, "both.txt", "both, at the place")
	writePlace(t, place, "place.txt", "at the place")
	d.start()
	waitPlace(t, place, "drive.txt", "in Drive")
	waitBackedUp(t, e, mirror, "place.txt", "at the place")
	waitPlace(t, place, "both.txt", "both, in Drive")
	var lost []string
	waitFor(t, "the version of the place in Lost and Found", func() bool {
		lost, _ = filepath.Glob(d.path("/"+drivekinds.LostName+"/My Drive/Mirror") + "/both (conflict *).txt")
		lost = slices.DeleteFunc(lost, func(p string) bool { return strings.Contains(p, "note") })
		return len(lost) == 1
	})
	if got, err := os.ReadFile(lost[0]); err != nil || string(got) != "both, at the place" {
		t.Fatalf("Lost and Found keeps %q, %v", got, err)
	}
	if notes, _ := filepath.Glob(d.path("/"+drivekinds.LostName+"/My Drive/Mirror") + "/*note*"); len(notes) != 1 {
		t.Fatalf("Lost and Found keeps the notes %q", notes)
	}
	if !holds(e, mirror, "both.txt", "both, in Drive") {
		t.Fatal("the version of the place took the place of Drive's in Drive")
	}
}

func TestAMirrorLeavesWhatItDoesNotTake(t *testing.T) {
	e := startEmu(t)
	mirror := e.Mkdir(e.Root(), "Mirror")
	e.WriteFile(mirror, "link.txt", []byte("in Drive"))
	closed := e.Mkdir(mirror, "closed")
	e.WriteFile(closed, "c.txt", []byte("c"))
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, nil)
	startMirror(t, d, "My Drive/Mirror", place)
	waitPlace(t, place, "link.txt", "in Drive")
	waitPlace(t, place, "closed/c.txt", "c")
	if err := os.Remove(filepath.Join(place, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/hostname", filepath.Join(place, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Lchown(filepath.Join(place, "link.txt"), testUID, testGID); err != nil {
		t.Fatal(err)
	}
	asRoot(t, "a folder of root lies at the place", func() {
		if err := os.Chown(filepath.Join(place, "closed"), 0, 0); err != nil {
			t.Fatal(err)
		}
	})
	writePlace(t, place, "after.txt", "after")
	waitBackedUp(t, e, mirror, "after.txt", "after")
	for path, want := range map[string]string{"Mirror/link.txt": "in Drive", "Mirror/closed/c.txt": "c"} {
		f, ok := e.ByPath(strings.Split(path, "/")...)
		if !ok || f.Trashed || string(f.Content) != want {
			t.Fatalf("%s in Drive is gone, in the trash or not as it was", path)
		}
	}
	requireLeftAtThePlace(t, place)
}

func requireLeftAtThePlace(t *testing.T, place string) {
	t.Helper()
	if to, err := os.Readlink(filepath.Join(place, "link.txt")); err != nil || to != "/etc/hostname" {
		t.Fatalf("the link at the place points to %q, %v", to, err)
	}
	asRoot(t, "the folder at the place is root's", func() {
		if got, err := os.ReadFile(filepath.Join(place, "closed", "c.txt")); err != nil || string(got) != "c" {
			t.Fatalf("closed/c.txt at the place reads %q, %v", got, err)
		}
	})
}
