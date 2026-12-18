//go:build e2e

package e2e

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func rewriteKeepingTime(t *testing.T, place, name, content string) {
	t.Helper()
	path := filepath.Join(place, name)
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	writePlace(t, place, name, content)
	if err := os.Chtimes(path, fi.ModTime(), fi.ModTime()); err != nil {
		t.Fatal(err)
	}
}

func TestAMirrorSeesAFileOfTheSameSizeAndTime(t *testing.T) {
	e := startEmu(t)
	mirror := e.Mkdir(e.Root(), "Mirror")
	e.WriteFile(mirror, "m.txt", []byte("mmmm"))
	k := e.WriteFile(mirror, "k.txt", []byte("kkkk"))
	n := e.WriteFile(mirror, "n.txt", []byte("nnnn"))
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, nil)
	startMirror(t, d, "My Drive/Mirror", place)
	for name, want := range map[string]string{"m.txt": "mmmm", "k.txt": "kkkk", "n.txt": "nnnn"} {
		waitPlace(t, place, name, want)
	}
	e.ResetRequests()
	if err := os.Chmod(filepath.Join(place, "n.txt"), 0o600); err != nil {
		t.Fatal(err)
	}
	rewriteKeepingTime(t, place, "m.txt", "MINE")
	waitBackedUp(t, e, mirror, "m.txt", "MINE")

	d.stop()
	rewriteKeepingTime(t, place, "k.txt", "KEEP")
	e.Update(k, func(f *driveemulator.File) { f.Content = []byte("drive edit") })
	d.start()
	waitPlace(t, place, "k.txt", "drive edit")
	var lost []string
	waitFor(t, "the version of the place in Lost and Found", func() bool {
		lost, _ = filepath.Glob(d.path("/Lost and Found (FastGD)/My Drive/Mirror") + "/k (conflict *).txt")
		lost = slices.DeleteFunc(lost, func(p string) bool { return strings.Contains(p, "note") })
		return len(lost) == 1
	})
	if got, err := os.ReadFile(lost[0]); err != nil || string(got) != "KEEP" {
		t.Fatalf("Lost and Found keeps %q, %v", got, err)
	}
	for _, r := range e.Requests() {
		if strings.Contains(r.Path, n) && r.Method != http.MethodGet {
			t.Fatalf("n.txt, whose rights alone changed, went to Drive: %s %s", r.Method, r.Path)
		}
	}
}

func TestAMirrorToAStreamKeepsAFileOfTheSameSizeAndTime(t *testing.T) {
	e := startEmu(t)
	mirror := e.Mkdir(e.Root(), "Mirror")
	e.WriteFile(mirror, "s.txt", []byte("ssss"))
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, nil)
	startMirror(t, d, "My Drive/Mirror", place)
	waitPlace(t, place, "s.txt", "ssss")

	release := e.HoldUploads()
	rewriteKeepingTime(t, place, "s.txt", "SSSS")
	done := startStream(t, d, place)
	waitFor(t, "the upload of s.txt to start", func() bool { return e.UploadsWaiting() > 0 })
	if bound(place) {
		t.Fatal("the place was bound while its file had not reached Drive")
	}
	release()
	select {
	case out := <-done:
		if !strings.Contains(out, "bound") {
			t.Fatalf("mount mode stream answered %q", out)
		}
	case <-time.After(waitWithin):
		t.Fatal("mount mode stream did not end")
	}
	if !holds(e, mirror, "s.txt", "SSSS") {
		t.Fatal("the folder was bound before the file of the place was in Drive")
	}
}
