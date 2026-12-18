//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func copyPlace(t *testing.T, d *daemon, files map[string]string) string {
	t.Helper()
	place := filepath.Join(places(t, d), "copy")
	for name, content := range files {
		path := filepath.Join(place, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(place, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := filepath.Walk(place, func(p string, _ os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		return os.Lchown(p, testUID, testGID)
	}); err != nil {
		t.Fatal(err)
	}
	return place
}

func waitContent(t *testing.T, path, want string) {
	t.Helper()
	waitFor(t, path+" to hold "+want, func() bool {
		got, err := os.ReadFile(path)
		return err == nil && string(got) == want
	})
}

func waitThere(t *testing.T, path string) {
	t.Helper()
	waitFor(t, path+" in the copy", func() bool {
		_, err := os.Lstat(path)
		return err == nil
	})
}

func requireContent(t *testing.T, path, want string) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Fatalf("%s holds %q, %v; want %q", path, got, err, want)
	}
}

func startCopy(t *testing.T, d *daemon, folder, place string) {
	t.Helper()
	if out := d.mustMount("add", "--mode", "download", folder, place); !strings.Contains(out, "being copied") {
		t.Fatalf("mount add answered %q", out)
	}
	if out := d.mustMount("list"); !strings.Contains(out, "download\tbound") {
		t.Fatalf("mount list shows %q, want a copy", out)
	}
}

func startEmuWithLateDownload(t *testing.T) (*emu, *atomic.Pointer[string]) {
	t.Helper()
	e := driveemulator.New(driveemulator.WithClock(fast))
	late := new(atomic.Pointer[string])
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		id := late.Load()
		if id != nil && r.URL.Query().Get("alt") == "media" && strings.Contains(r.URL.Path+"/", "/files/"+*id+"/") {
			time.Sleep(3 * time.Second)
		}
		e.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return &emu{Emulator: e, srv: srv}, late
}

func TestADownloadCopyLiesAtItsPlace(t *testing.T) {
	e, late := startEmuWithLateDownload(t)
	docs := e.Mkdir(e.Root(), "Docs")
	at := time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)
	e.Put(driveemulator.File{Name: "a.txt", Parents: []string{docs}, Content: []byte("a"), Modified: at})
	theirs := e.Put(driveemulator.File{
		Name: "theirs.txt", Parents: []string{docs}, Content: []byte("t"), CannotModify: true,
	})
	late.Store(&theirs)
	sub := e.Mkdir(docs, "sub")
	e.WriteFile(sub, "b.txt", []byte("drive b"))
	e.Mkdir(docs, "empty")
	e.WriteGoogleFile(docs, "Plan", "application/vnd.google-apps.document")
	d := newDaemon(t, e)

	umask := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(umask) })
	d.start()
	place := copyPlace(t, d, map[string]string{"a.txt": "a", "sub/b.txt": "local b", "mine.txt": "mine"})
	startCopy(t, d, "My Drive/Docs", place)
	waitContent(t, filepath.Join(place, "sub/b.txt"), "drive b")
	if _, err := os.Stat(filepath.Join(place, "sub/b (1).txt")); !os.IsNotExist(err) {
		t.Fatalf("the copy went next to the file of the same name: %v", err)
	}
	requireContent(t, filepath.Join(place, "a.txt"), "a")
	requireContent(t, filepath.Join(place, "mine.txt"), "mine")
	waitThere(t, filepath.Join(place, "theirs.txt"))
	requireCopyFile(t, filepath.Join(place, "theirs.txt"), 0o444, time.Time{})
	requireCopyFile(t, filepath.Join(place, "a.txt"), -1, time.Time{})
	requireCopyFile(t, filepath.Join(place, "sub/b.txt"), 0o644, time.Time{})
	waitFor(t, "the empty folder of Drive in the copy with the dir_mode of the config", func() bool {
		fi, err := os.Stat(filepath.Join(place, "empty"))
		return err == nil && fi.IsDir() && fi.Mode().Perm() == 0o755
	})
	if fi, err := os.Stat(filepath.Join(place, "a.txt")); err != nil || fi.Mode().Perm() != 0o644 {
		t.Fatalf("a file of the copy has not the file_mode of the config: %v, %v", fi, err)
	}
	waitFor(t, "the Google Doc in the copy as a link file", func() bool {
		got, err := os.ReadFile(filepath.Join(place, "Plan.gdoc"))
		return err == nil && strings.Contains(string(got), "docs.google.com")
	})
	e.Put(driveemulator.File{Name: "new.txt", Parents: []string{docs}, Content: []byte("n"), Modified: at})
	waitContent(t, filepath.Join(place, "new.txt"), "n")
	requireCopyFile(t, filepath.Join(place, "new.txt"), 0o644, at)
}

func requireCopyFile(t *testing.T, path string, mode int, at time.Time) {
	t.Helper()
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		t.Fatal(err)
	}
	if st.Uid != testUID || st.Gid != testGID {
		t.Errorf("%s belongs to %d:%d, want %d:%d", path, st.Uid, st.Gid, testUID, testGID)
	}
	if mode >= 0 && int(st.Mode&0o777) != mode {
		t.Errorf("%s has the mode %o, want %o", path, st.Mode&0o777, mode)
	}
	if !at.IsZero() && time.Unix(st.Mtim.Unix()).UTC() != at {
		t.Errorf("%s was changed at %v, want %v", path, time.Unix(st.Mtim.Unix()).UTC(), at)
	}
}

func TestADownloadCopyFollowsDriveOneWay(t *testing.T) {
	e := startEmu(t)
	docs := e.Mkdir(e.Root(), "Docs")
	a := e.WriteFile(docs, "a.txt", []byte("a1"))
	c := e.WriteFile(docs, "c.txt", []byte("c1"))
	gone := e.WriteFile(docs, "gone.txt", []byte("g"))
	moved := e.WriteFile(docs, "old.txt", []byte("o"))
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, nil)
	startCopy(t, d, "My Drive/Docs", place)
	waitContent(t, filepath.Join(place, "old.txt"), "o")
	d.stop()
	if err := os.WriteFile(filepath.Join(place, "a.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	d.start()
	if err := os.Remove(filepath.Join(place, "c.txt")); err != nil {
		t.Fatal(err)
	}
	e.Update(a, func(f *driveemulator.File) { f.Content = []byte("a2") })
	e.Delete(gone)
	e.Update(moved, func(f *driveemulator.File) { f.Name = "new.txt" })
	waitContent(t, filepath.Join(place, "a.txt"), "a2")
	waitContent(t, filepath.Join(place, "new.txt"), "o")
	requireContent(t, filepath.Join(place, "old.txt"), "o")
	requireContent(t, filepath.Join(place, "gone.txt"), "g")
	if _, err := os.Stat(filepath.Join(place, "c.txt")); !os.IsNotExist(err) {
		t.Fatalf("the file deleted at the place came back: %v", err)
	}
	e.Update(c, func(f *driveemulator.File) { f.Content = []byte("c2") })
	waitContent(t, filepath.Join(place, "c.txt"), "c2")
	if f, _ := e.Get(a); string(f.Content) != "a2" {
		t.Fatalf("the change at the place went to Drive: %q", f.Content)
	}
}

func TestADownloadCopyNeedsRoom(t *testing.T) {
	e := startEmu(t)
	docs := e.Mkdir(e.Root(), "Docs")
	e.WriteFile(docs, "a.txt", []byte("a"))
	d := newDaemon(t, e)
	d.start()
	small := filepath.Join(places(t, d), "small")
	if err := os.MkdirAll(small, 0o755); err != nil {
		t.Fatal(err)
	}
	opts := fmt.Sprintf("size=16m,uid=%d,gid=%d", testUID, testGID)
	if err := syscall.Mount("tmpfs", small, "tmpfs", 0, opts); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Unmount(small, syscall.MNT_DETACH) })
	out, err := d.mountCmd("add", "--mode", "download", "My Drive/Docs", small)
	if err == nil || !strings.Contains(out, "needs") || !strings.Contains(out, "MiB") {
		t.Fatalf("a copy onto a disk without room: %v, %q", err, out)
	}
	if list := d.mustMount("list"); strings.Contains(list, small) {
		t.Fatalf("the refused copy is in the list: %q", list)
	}
}

func TestADownloadCopyGoesIntoAClosedHome(t *testing.T) {
	addDaemonUser(t)
	setFuseConf(t, "user_allow_other\n")
	e := startEmu(t)
	workDocs(e)
	d := newDaemon(t, e)
	d.becomesFastgd()
	d.start()
	at := places(t, d)
	home := filepath.Join(at, "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(home, testUID, testGID); err != nil {
		t.Fatal(err)
	}
	if out := d.mustMount("add", "--mode", "download", "My Drive/Work", home+"/Drive"); !strings.Contains(out,
		"being copied") {
		t.Fatalf("mount add answered %q", out)
	}
	waitContent(t, filepath.Join(home, "Drive", "Docs", "a.txt"), "a")
	requireCopyFile(t, filepath.Join(home, "Drive", "Docs", "a.txt"), 0o644, time.Time{})
}
