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
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
)

func TestAMirrorTakesDrivesVersionWhileTheKernelHoldsTheOldName(t *testing.T) {
	e := startEmu(t)
	mirror := e.Mkdir(e.Root(), "Mirror")
	both := e.WriteFile(mirror, "both.txt", []byte("before"))
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, nil)
	startMirror(t, d, "My Drive/Mirror", place)
	waitPlace(t, place, "both.txt", "before")
	d.stop()

	e.Update(both, func(f *driveemulator.File) { f.Content = []byte("both, in Drive") })
	writePlace(t, place, "both.txt", "both, at the place")
	d.env = append(d.env, "FASTGD_PAUSE_AT="+kernelview.NoteStep+"=3s")
	d.start()
	waitPlace(t, place, "both.txt", "both, in Drive")
	if !strings.Contains(d.out.String(), "the daemon waits at the step") {
		t.Fatal("the daemon never waited at kernelview.NoteStep")
	}
	var lost []string
	waitFor(t, "the version of the place in Lost and Found", func() bool {
		lost, _ = filepath.Glob(d.path("/"+drivekinds.LostName+"/My Drive/Mirror") + "/both (conflict *).txt")
		lost = slices.DeleteFunc(lost, func(p string) bool { return strings.Contains(p, "note") })
		return len(lost) == 1
	})
	if got, err := os.ReadFile(lost[0]); err != nil || string(got) != "both, at the place" {
		t.Fatalf("Lost and Found keeps %q, %v", got, err)
	}
}
