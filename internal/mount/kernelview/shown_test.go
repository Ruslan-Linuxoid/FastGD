//go:build testhooks

package kernelview_test

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/conflicts"
)

func TestAnyChangeOfNamesTellsTheKernel(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	ids := fstest.Dups(env)
	env.Start()
	rec := &fstest.Recorder{}
	env.FS.SetNotifier(rec)
	root := env.MustResolve("").Ino
	store := env.FS.Store()
	oldest, err := store.ByID(ids[0])
	if err != nil {
		t.Fatal(err)
	}

	failed := errors.New("the change did not happen")
	err = env.FS.ChangeShown(func(database.Visible) error { return failed }, oldest)
	env.FS.WaitTold()
	if !errors.Is(err, failed) || len(rec.Entries)+len(rec.Inodes) != 0 {
		t.Fatalf("a change that failed gave %v and told the kernel %q %q", err, rec.Entries, rec.Inodes)
	}

	placed := oldest
	placed.Name = "first.jpg"
	err = env.FS.ChangeShown(func(v database.Visible) error {
		return conflicts.Rename(v, oldest, filetree.Key(oldest.Parent), "first.jpg", nil)
	},
		oldest, placed)
	if err != nil {
		t.Fatal(err)
	}
	env.FS.WaitTold()
	if !fstest.Heard(rec, root, "IMG.jpg", "first.jpg") {
		t.Fatalf("the kernel heard only %q", rec.Entries)
	}
}

func TestUndoneTimeTellsTheKernel(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Emu.WriteFile(env.Emu.Root(), "a.txt", []byte("x"))
	env.Emu.SetUploadFault(func(string) int { return http.StatusBadRequest })
	env.Start()
	a := env.MustResolve("a.txt")
	if err := env.FS.Files.SetMtime(a.Ino, a.Mtime.Add(-48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	rec := &fstest.Recorder{}
	env.FS.SetNotifier(rec)
	fstest.Rounds(env, 6)
	if now := env.MustResolve("a.txt"); !now.Mtime.Equal(a.Mtime) {
		t.Fatalf("scenario not built: the time is %v, Drive's is %v", now.Mtime, a.Mtime)
	}
	env.FS.WaitTold()
	if !fstest.ToldOf(rec, a.Ino) {
		t.Fatalf("the kernel was not told of the file whose time went back: %q", rec.Inodes)
	}
}

func TestLocalVersionInLostAndFoundTellsItsMode(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id, _ := fstest.Report(t, env)
	ino := env.MustResolve("Reports/2026/a.odt").Ino
	env.Emu.Update(id, func(f *driveemulator.File) { f.CannotModify = true })
	fstest.Poll(t, env)
	if a := env.MustResolve("Reports/2026/a.odt"); a.Mode&0o777 != 0o444 {
		t.Fatalf("scenario not built: the mode is %o after the owner took the right", a.Mode&0o777)
	}
	rec := &fstest.Recorder{}
	env.FS.SetNotifier(rec)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = []byte("theirs") })
	fstest.Poll(t, env)
	names := fstest.LostNames(env, fstest.LostDir+"/Reports/2026")
	if len(names) != 1 {
		t.Fatalf("scenario not built: Lost and Found holds %q", names)
	}
	lost := env.MustResolve(fstest.LostDir + "/Reports/2026/" + names[0])
	if lost.Ino != ino || lost.Mode&0o777 != 0o644 {
		t.Fatalf("scenario not built: the local version has the inode %d, mode %o", lost.Ino, lost.Mode&0o777)
	}
	env.FS.WaitTold()

	told := 0
	for _, n := range rec.Inodes {
		if n == fstest.FmtInode(ino, false) {
			told++
		}
	}
	if told < 2 {
		t.Fatalf("the kernel was not told of the mode of the local version after the move: %q", rec.Inodes)
	}
}

func TestVisibleChangesAreTakenOnlyByTheNotifier(t *testing.T) {
	t.Parallel()
	dirs := []string{"../filesystem", "../../content/localedits", "../../content/contentcache", "../fuseserver",
		"../../../cmd/fastgd"}
	for _, dir := range dirs {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no sources in %s: %v", dir, err)
		}
		for _, p := range files {
			if strings.HasSuffix(p, "_test.go") {
				continue
			}
			src, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(src, []byte(".Visible()")) {
				t.Errorf("%s takes the visible changes of the store itself", p)
			}
		}
	}
}

func TestSizeTakenUpAfterTheStartTellsTheKernel(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	fstest.WriteFile(t, env, "", "f.bin", testenv.RandomBytes(100000, 890))
	id := fstest.Item(t, env, "f.bin").ID
	if err := env.FS.Close(); err != nil {
		t.Fatal(err)
	}
	env.FS = nil

	fd, err := os.OpenFile(fstest.ContentFile(env, id), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fd.Write(testenv.RandomBytes(50000, 891)); err != nil {
		t.Fatal(err)
	}
	fd.Close()
	var failing atomic.Bool
	failing.Store(true)
	env.Tune = func(o *filesystem.Options) {
		o.Fault = func(step string) error {
			if step == localedits.StepSize && failing.Load() {
				return syscall.EMFILE
			}
			return nil
		}
	}
	if _, err := env.Open(); err != nil {
		t.Fatal(err)
	}
	rec := &fstest.Recorder{}
	env.FS.SetNotifier(rec)
	a := env.MustResolve("f.bin")
	if a.Size != 100000 {
		t.Fatalf("scenario not built: the size is %d before the file is taken up", a.Size)
	}
	failing.Store(false)
	fstest.UploadAll(t, env)
	if now := env.MustResolve("f.bin"); now.Size != 150000 {
		t.Fatalf("scenario not built: the size is %d after the file was taken up", now.Size)
	}
	env.FS.WaitTold()
	if !fstest.ToldOf(rec, a.Ino) {
		t.Fatalf("the kernel was not told of the file whose size changed: %q", rec.Inodes)
	}
}
