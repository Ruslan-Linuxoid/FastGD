//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

const backupWithin = time.Minute

func waitBackedUp(t *testing.T, e *emu, parent, name, want string) {
	t.Helper()
	waitFor(t, name+" in Drive holding "+want, func() bool { return holds(e, parent, name, want) })
}

func waitFolderInDrive(t *testing.T, e *emu, path ...string) driveemulator.File {
	t.Helper()
	var f driveemulator.File
	waitFor(t, strings.Join(path, "/")+" in Drive", func() bool {
		var ok bool
		f, ok = e.ByPath(path...)
		return ok
	})
	return f
}

func writePlace(t *testing.T, place, name, content string) {
	t.Helper()
	p := filepath.Join(place, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Lchown(p, testUID, testGID); err != nil {
		t.Fatal(err)
	}
}

func startBackup(t *testing.T, d *daemon, folder, place string) {
	t.Helper()
	if out := d.mustMount("add", "--mode", "backup", folder, place); !strings.Contains(out, "added") {
		t.Fatalf("mount add answered %q", out)
	}
	d.stop()
	d.start()
	if out := d.mustMount("list"); !strings.Contains(out, "backup\tbound") {
		t.Fatalf("mount list shows %q, want a backup", out)
	}
}

func TestABackupPutsThePlaceInDrive(t *testing.T) {
	e := startEmu(t)
	backup := e.Mkdir(e.Root(), "Backup")
	e.WriteFile(backup, "same.txt", []byte("same"))
	diff := e.WriteFile(backup, "diff.txt", []byte("drive"))
	e.WriteFile(backup, "drive-only.txt", []byte("d"))
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, map[string]string{"a.txt": "a", "same.txt": "same", "diff.txt": "local",
		"sub/b.txt": "b", ".~lock.a.txt#": "lock", "a.txt.swp": "swap", "~$a.docx": "word"})
	if err := os.Symlink("a.txt", filepath.Join(place, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Lchown(filepath.Join(place, "link"), testUID, testGID); err != nil {
		t.Fatal(err)
	}
	startBackup(t, d, "My Drive/Backup", place)
	waitBackedUp(t, e, backup, "diff.txt", "local")
	waitBackedUp(t, e, backup, "a.txt", "a")
	sub := waitFolderInDrive(t, e, "Backup", "sub")
	waitBackedUp(t, e, sub.ID, "b.txt", "b")

	writePlace(t, place, "later.txt", "l")
	waitBackedUp(t, e, backup, "later.txt", "l")
	for _, name := range []string{"same (1).txt", "diff (1).txt", ".~lock.a.txt#", "a.txt.swp", "~$a.docx", "link"} {
		if _, ok := e.ByPath("Backup", name); ok {
			t.Errorf("%s is in Drive", name)
		}
	}
	if len(e.Revisions(diff)) < 2 {
		t.Error("the version of Drive the place took the place of is not in its history")
	}
	if !holds(e, backup, "drive-only.txt", "d") {
		t.Error("a file of Drive the place does not hold is gone")
	}
	d.logsOnce("a symbolic link stays out of Drive")
}

func TestABackupGoesOneWay(t *testing.T) {
	e := startEmu(t)
	backup := e.Mkdir(e.Root(), "Backup")
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, map[string]string{"a.txt": "a1", "b.txt": "b", "c.txt": "c1", "gone.txt": "g"})
	startBackup(t, d, "My Drive/Backup", place)
	for name, want := range map[string]string{"a.txt": "a1", "b.txt": "b", "c.txt": "c1", "gone.txt": "g"} {
		waitBackedUp(t, e, backup, name, want)
	}
	c, _ := e.ByPath("Backup", "c.txt")
	e.Update(c.ID, func(f *driveemulator.File) { f.Content = []byte("c in Drive") })
	d.stop()
	writePlace(t, place, "a.txt", "a2")
	d.start()
	writePlace(t, place, "new.txt", "n")
	if err := os.Rename(filepath.Join(place, "b.txt"), filepath.Join(place, "b2.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(place, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	waitBackedUp(t, e, backup, "a.txt", "a2")
	waitBackedUp(t, e, backup, "new.txt", "n")
	waitBackedUp(t, e, backup, "b2.txt", "b")
	for name, want := range map[string]string{"b.txt": "b", "gone.txt": "g", "c.txt": "c in Drive"} {
		if !holds(e, backup, name, want) {
			t.Errorf("%s left Drive or changed there", name)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(place, "c.txt")); string(got) != "c1" {
		t.Fatalf("the change in Drive came to the place: %q", got)
	}
	writePlace(t, place, "c.txt", "c2")
	waitBackedUp(t, e, backup, "c.txt", "c2")
	requireAFolderMadeLaterIsWatched(t, e, place)
	requireAFolderOfRootStaysOut(t, d, e, place, backup)
}

func requireAFolderMadeLaterIsWatched(t *testing.T, e *emu, place string) {
	t.Helper()
	made := filepath.Join(filepath.Dir(place), "later")
	if err := os.Mkdir(made, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Lchown(made, testUID, testGID); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(made, filepath.Join(place, "later")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the folder later in Drive", func() bool {
		_, ok := e.ByPath("Backup", "later")
		return ok
	})

	writePlace(t, place, "later/x.txt", "x")
	later, _ := e.ByPath("Backup", "later")
	waitBackedUp(t, e, later.ID, "x.txt", "x")
}

func requireAFolderOfRootStaysOut(t *testing.T, d *daemon, e *emu, place, backup string) {
	t.Helper()
	asRoot(t, "root makes a folder at the place", func() {
		if err := os.Mkdir(filepath.Join(place, "of-root"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(place, "of-root", "r.txt"), []byte("r"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	writePlace(t, place, "after-root.txt", "after")
	waitBackedUp(t, e, backup, "after-root.txt", "after")
	if _, ok := e.ByPath("Backup", "of-root"); ok {
		t.Error("the folder of root is in Drive")
	}
	d.logsOnce("the folder of-root is not watched")

	d.waitLog("goes to Drive with the pass every " + roothelper.BackupEvery.String() + "\"")
}

func TestABackupSeesAFileOfTheSameSizeAndTime(t *testing.T) {
	e := startEmu(t)
	backup := e.Mkdir(e.Root(), "Backup")
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, map[string]string{"a.txt": "aaaa", "b.txt": "bbbb"})
	startBackup(t, d, "My Drive/Backup", place)
	waitBackedUp(t, e, backup, "a.txt", "aaaa")
	waitBackedUp(t, e, backup, "b.txt", "bbbb")
	for name, content := range map[string]string{"a.txt": "AAAA", "b.txt": "BBBB"} {
		path := filepath.Join(place, name)
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if name == "a.txt" {

			writePlace(t, place, name, content)
		} else {

			writePlace(t, place, "new.tmp", content)
			if err := os.Rename(filepath.Join(place, "new.tmp"), path); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Chtimes(path, fi.ModTime(), fi.ModTime()); err != nil {
			t.Fatal(err)
		}
	}
	waitBackedUp(t, e, backup, "a.txt", "AAAA")
	waitBackedUp(t, e, backup, "b.txt", "BBBB")
}
