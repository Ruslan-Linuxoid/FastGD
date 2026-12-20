//go:build e2e

package e2e

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func startStream(t *testing.T, d *daemon, place string) <-chan string {
	t.Helper()
	out := make(chan string, 1)
	cmd := rootCmd(context.Background(), daemonBin(t), "mount", "mode", "--config",
		filepath.Join(d.dir, "config.toml"), place, "stream")
	go func() {
		got, err := cmd.CombinedOutput()
		if err != nil {
			got = append(got, []byte(" "+err.Error())...)
		}
		out <- string(got)
	}()
	return out
}

func requireCopyAt(t *testing.T, place, want string) {
	t.Helper()
	waitPlace(t, place, "a.txt", want)
	if bound(place) {
		t.Fatalf("%s is still bound", place)
	}
}

func TestTheModeOfABindingChanges(t *testing.T) {
	e := startEmu(t)
	docs := workDocs(e)
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, nil)
	d.mustMount("add", "My Drive/Work/Docs", place)
	requireA(t, place+"/a.txt")

	if out := d.mustMount("mode", place, "download"); !strings.Contains(out, "being copied") {
		t.Fatalf("mount mode download answered %q", out)
	}
	requireCopyAt(t, place, "a")
	d.mustMount("mode", place, "mirror")
	writePlace(t, place, "m.txt", "m")
	waitBackedUp(t, e, docs, "m.txt", "m")
	d.mustMount("mode", place, "backup")
	writePlace(t, place, "b.txt", "b")
	waitBackedUp(t, e, docs, "b.txt", "b")
	if out := d.mustMount("list"); !strings.Contains(out, "backup\tbound") {
		t.Fatalf("mount list shows %q", out)
	}

	e.SetOffline(true)
	writePlace(t, place, "a.txt", "edited at the place")
	done := startStream(t, d, place)

	fast.Sleep(5 * copyEvery)
	if bound(place) {
		t.Fatal("the place was bound while its edit had not reached Drive")
	}
	if !strings.Contains(d.mustMount("list"), "backup to stream") {
		t.Fatal("mount list does not tell that the copy is on its way to a stream")
	}
	e.SetOffline(false)
	select {
	case out := <-done:
		if !strings.Contains(out, "bound") {
			t.Fatalf("mount mode stream answered %q", out)
		}
	case <-fast.After(onFast(2 * backupWithin)):
		t.Fatal("mount mode stream did not end")
	}
	if !holds(e, docs, "a.txt", "edited at the place") {
		t.Fatal("the folder was bound before the edit of the place was in Drive")
	}
	if !bound(place) {
		t.Fatal("the place is no binding")
	}
	requireContentAt(t, place+"/a.txt", "edited at the place")
}

func TestASwitchGoesOnAfterACrash(t *testing.T) {
	e := startEmu(t)
	docs := workDocs(e)
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, nil)
	d.mustMount("add", "--mode", "mirror", "My Drive/Work/Docs", place)
	d.stop()
	d.start()
	requireCopyAt(t, place, "a")
	e.SetOffline(true)
	writePlace(t, place, "a.txt", "edited before the crash")
	startStream(t, d, place)
	waitFor(t, "the switch under way", func() bool {
		return strings.Contains(d.mustMount("list"), "to stream")
	})
	d.kill()
	got, err := os.ReadFile(filepath.Join(place, "a.txt"))
	if string(got) != "edited before the crash" && !holds(e, docs, "a.txt", "edited before the crash") {
		t.Fatalf("the edit is neither at the place nor in Drive: the place holds %q, %v", got, err)
	}
	e.SetOffline(false)
	d.start()
	waitFor(t, "the place bound after the start", func() bool { return bound(place) })
	if !holds(e, docs, "a.txt", "edited before the crash") {
		t.Fatal("the edit made before the crash is not in Drive")
	}
}

func requireContentAt(t *testing.T, path, want string) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Fatalf("%s reads %q, %v; want %q", path, got, err, want)
	}
}

func TestADownloadTurnedStreamLeavesTheFilesOfTheOwner(t *testing.T) {
	e := startEmu(t)
	docs := workDocs(e)
	d := newDaemon(t, e)
	d.start()
	e.WriteFile(docs, "edited.txt", []byte("drive"))
	place := copyPlace(t, d, map[string]string{"mine.txt": "mine", "own/x.txt": "x"})
	d.mustMount("add", "--mode", "download", "My Drive/Work/Docs", place)
	requireCopyAt(t, place, "a")
	waitPlace(t, place, "edited.txt", "drive")
	writePlace(t, place, "edited.txt", "edited at the place")
	out := <-startStream(t, d, place)
	if !strings.Contains(out, "bound") || !bound(place) {
		t.Fatalf("mount mode stream answered %q, bound %v", out, bound(place))
	}
	requireContentAt(t, place+"/a.txt", "a")
	d.stop()
	d.start()
	waitFor(t, "the binding over the files of the owner after a start", func() bool {
		return bound(place)
	})
	d.mustMount("remove", place)
	requireContentAt(t, place+"/mine.txt", "mine")
	requireContentAt(t, place+"/own/x.txt", "x")
	requireContentAt(t, place+"/edited.txt", "edited at the place")
	if _, err := os.Stat(place + "/a.txt"); !os.IsNotExist(err) {
		t.Fatalf("the file of the copy stayed at the place: %v", err)
	}
}

func TestAMirrorTurnedStreamTrashesNothing(t *testing.T) {
	e := startEmu(t)
	mirror := e.Mkdir(e.Root(), "Mirror")
	a := e.WriteFile(mirror, "a.txt", []byte("a"))
	b := e.WriteFile(mirror, "b.txt", []byte("b"))
	e.WriteFile(e.Mkdir(mirror, "sub"), "s.txt", []byte("s"))
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, nil)
	startMirror(t, d, "My Drive/Mirror", place)
	waitPlace(t, place, "sub/s.txt", "s")
	asRoot(t, "a file of root lies at the place", func() {
		if err := os.Chown(filepath.Join(place, "sub", "s.txt"), 0, 0); err != nil {
			t.Fatal(err)
		}
	})
	done := startStream(t, d, place)
	waitPlace(t, place, "a.txt", "")

	fast.Sleep(5 * (copyEvery + pollEvery))
	requireNotTrashed(t, e, a, b)
	if bound(place) {
		t.Fatal("the place was bound while a file of another user lay in it")
	}
	asRoot(t, "root gives its file at the place to the owner", func() {
		if err := os.Chown(filepath.Join(place, "sub", "s.txt"), testUID, testGID); err != nil {
			t.Fatal(err)
		}
	})
	select {
	case out := <-done:
		if !strings.Contains(out, "bound") {
			t.Fatalf("mount mode stream answered %q", out)
		}
	case <-fast.After(onFast(2 * backupWithin)):
		t.Fatal("mount mode stream did not end")
	}
	requireContentAt(t, place+"/a.txt", "a")
	requireNotTrashed(t, e, a)
}

func requireNotTrashed(t *testing.T, e *emu, ids ...string) {
	t.Helper()
	for _, id := range ids {
		if f, ok := e.Get(id); !ok || f.Trashed {
			t.Fatalf("%s is in the trash of Drive or gone from it", id)
		}
	}
}
