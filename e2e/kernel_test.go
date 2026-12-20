//go:build e2e

package e2e

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
)

func (d *daemon) inDB(queries ...string) {
	d.t.Helper()
	asService(d.t, "the database is in the cache of the service, and the daemon opens it after", func() {
		db, err := sql.Open("sqlite", filepath.Join(d.cache, "meta.db"))
		if err != nil {
			d.t.Fatal(err)
		}
		defer db.Close()
		for _, q := range queries {
			if _, err := db.ExecContext(d.t.Context(), q); err != nil {
				d.t.Fatal(q, err)
			}
		}
	})
}

func failing(status, path string) bool { return strings.Contains(status, "\n  My Drive/"+path+"\n") }

func TestUndoneChangesShowOnOpenFiles(t *testing.T) {
	e := startEmu(t)
	e.WriteFile(e.Root(), "timed.txt", []byte("drive's"))
	id := e.WriteFile(e.Root(), "edited.txt", []byte("drive's"))
	d := newDaemon(t, e)
	d.start()

	timed, w, edited, was := openTheTimedAndTheEditedFile(t, d)
	e.Update(id, func(f *driveemulator.File) { f.CannotModify = true })
	waitFor(t, "the mode of a file its owner made read-only", func() bool {
		return permOf(t, edited) == 0o400
	})

	e.SetUploadFault(func(string) int { return 400 })
	setTheTimeOfTheOpenFile(t, d, timed, was)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "Drive to refuse both changes", func() bool {
		out := status(t, d)
		return failing(out, "timed.txt") && failing(out, "edited.txt")
	})
	waitFor(t, "both changes to be undone", func() bool {
		out := status(t, d)
		return strings.Contains(out, "lost & found: 1 ") && !failing(out, "timed.txt") && !failing(out, "edited.txt")
	})

	waitFor(t, "Drive's time on the open file", func() bool {
		fi, err := timed.Stat()
		return err == nil && fi.ModTime().Equal(was.ModTime())
	})
	waitFor(t, "the mode of the local version on the open file", func() bool {
		return permOf(t, edited) == 0o600
	})
}

func openTheTimedAndTheEditedFile(t *testing.T, d *daemon) (timed, w, edited *os.File, was os.FileInfo) {
	t.Helper()
	timed, err := os.Open(d.path("timed.txt"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { timed.Close() })
	was, err = timed.Stat()
	if err != nil {
		t.Fatal(err)
	}
	w, err = os.OpenFile(d.path("edited.txt"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.WriteAt([]byte("mine"), 0); err != nil {
		t.Fatal(err)
	}
	edited, err = os.Open(d.path("edited.txt"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { edited.Close() })
	return timed, w, edited, was
}

func permOf(t *testing.T, f *os.File) os.FileMode {
	t.Helper()
	fi, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	return fi.Mode().Perm()
}

func setTheTimeOfTheOpenFile(t *testing.T, d *daemon, timed *os.File, was os.FileInfo) {
	t.Helper()
	set := was.ModTime().Add(-48 * time.Hour)
	if err := os.Chtimes(d.path("timed.txt"), set, set); err != nil {
		t.Fatal(err)
	}
	fi, err := timed.Stat()
	if err != nil || !fi.ModTime().Equal(set) {
		t.Fatalf("scenario not built: after the program set the time the open file shows %v: %v", fi, err)
	}
}

func TestSizeTakenUpAfterTheStartShowsThroughTheKernel(t *testing.T) {
	e := startEmu(t)
	e.SetUploadFault(func(name string) int {
		if name == "f.bin" {
			return 503
		}
		return 0
	})
	d := newDaemon(t, e)
	d.start()
	if err := os.WriteFile(d.path("f.bin"), testenv.RandomBytes(100000, 95), 0o644); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "the size of f.bin in the database", func() bool { return sizeInDatabase(t, d, "f.bin") == 100000 })
	d.stop()
	dir, away := hideTheContentAfterAnAppend(t, d)
	d.start()
	size := func() int64 {
		fi, err := os.Stat(d.path("f.bin"))
		if err != nil {
			t.Fatal(err)
		}
		return fi.Size()
	}
	if n := size(); n != 100000 {
		t.Fatalf("scenario not built: before the file is taken up it shows %d bytes", n)
	}
	asService(t, "the content comes back into the cache of the service as a later run finds it", func() {
		if err := os.Remove(dir); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(away, dir); err != nil {
			t.Fatal(err)
		}
	})
	waitFor(t, "the size the content has on the disk", func() bool { return size() == 150000 })
}

func hideTheContentAfterAnAppend(t *testing.T, d *daemon) (dir, away string) {
	t.Helper()
	away = filepath.Join(serviceDir(t, filepath.Join(d.dir, "aside")), "away")
	asService(t, "a killed run of the service leaves its cache so", func() {
		dir = hideContent(t, d, away)
	})
	return dir, away
}

func hideContent(t *testing.T, d *daemon, away string) string {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(d.cache, "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	var id string
	err = db.QueryRowContext(t.Context(), `SELECT id FROM items WHERE name = 'f.bin'`).Scan(&id)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}

	dir := filepath.Dir(contentcache.PathIn(filesystem.ContentDir(d.cache), id))
	fd, err := os.OpenFile(filepath.Join(dir, id), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fd.Write(testenv.RandomBytes(50000, 96)); err != nil {
		t.Fatal(err)
	}
	fd.Close()

	if err := os.Rename(dir, away); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func sizeInDatabase(t *testing.T, d *daemon, name string) int64 {
	t.Helper()
	n := int64(-1)
	asService(t, "the database is in the cache of the service", func() {
		db, err := sql.Open("sqlite", "file:"+filepath.Join(d.cache, "meta.db")+"?mode=ro")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if err := db.QueryRowContext(t.Context(), `SELECT size FROM items WHERE name = ?`, name).Scan(&n); err != nil {
			n = -1
		}
	})
	return n
}
