//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"testing"
)

func TestASecondSaveAtAMirrorGoesToDrive(t *testing.T) {
	e := startEmu(t)
	mirror := e.Mkdir(e.Root(), "Mirror")
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, map[string]string{"m.txt": "v0"})
	startMirror(t, d, "My Drive/Mirror", place)
	waitBackedUp(t, e, mirror, "m.txt", "v0")
	writePlace(t, place, "m.txt", "v1 at the place")
	waitBackedUp(t, e, mirror, "m.txt", "v1 at the place")
	writePlace(t, place, "m.txt", "v2 at the place!")
	waitBackedUp(t, e, mirror, "m.txt", "v2 at the place!")

	fast.Sleep(5 * copyEvery)
	if got, err := os.ReadFile(filepath.Join(place, "m.txt")); err != nil || string(got) != "v2 at the place!" {
		t.Fatalf("the place holds %q, %v; want the second save", got, err)
	}
	if !holds(e, mirror, "m.txt", "v2 at the place!") {
		t.Fatal("Drive lost the second save")
	}
	if _, ok := e.ByPath("Lost and Found (FastGD)"); ok {
		t.Fatal("a save of the place went to Lost and Found")
	}
}
