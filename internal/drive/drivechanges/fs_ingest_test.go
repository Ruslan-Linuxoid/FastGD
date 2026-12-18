//go:build testhooks

package drivechanges_test

import (
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestAttributesComeFromDrive(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	emu := env.Emu
	mtime := time.Date(2025, 6, 7, 8, 9, 10, 123e6, time.UTC)
	dir := emu.Put(driveemulator.File{Name: "dir", MimeType: driveemulator.MimeFolder, Parents: []string{emu.Root()},
		Modified: mtime})
	emu.Put(driveemulator.File{Name: "f.bin", MimeType: "application/octet-stream", Parents: []string{dir},
		Content: make([]byte, 12345), Modified: mtime})
	env.Start()

	f := env.MustResolve("dir/f.bin")
	if f.Mode != syscall.S_IFREG|0o644 || f.Size != 12345 || !f.Mtime.Equal(mtime) || f.UID != testenv.UID ||
		f.GID != testenv.GID {
		t.Fatalf("file attr %+v", f)
	}
	d := env.MustResolve("dir")
	if d.Mode != syscall.S_IFDIR|0o755 || !d.Mtime.Equal(mtime) || d.UID != testenv.UID || d.GID != testenv.GID {
		t.Fatalf("dir attr %+v", d)
	}
}

func TestLookupInsideAFileIsENOTDIR(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Emu.WriteFile(env.Emu.Root(), "f", []byte("x"))
	env.Start()
	_, err := env.FS.Nodes.Lookup(env.MustResolve("f").Ino, "x")
	testenv.RequireErrno(t, err, syscall.ENOTDIR)
}

func TestInodeNumbersStayAcrossARestart(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	dir := env.Emu.Mkdir(env.Emu.Root(), "dir")
	old := env.Emu.WriteFile(dir, "f", []byte("x"))
	env.Start()
	was := map[string]uint64{}
	for _, p := range []string{"dir", "dir/f"} {
		was[p] = env.MustResolve(p).Ino
	}
	env.Restart()
	for p, ino := range was {
		if now := env.MustResolve(p).Ino; now != ino {
			t.Fatalf("after a restart %s has the inode %d, want the %d it had", p, now, ino)
		}
	}
	env.Emu.Delete(old)
	env.Emu.WriteFile(dir, "f", []byte("another"))
	fstest.Poll(t, env)
	if now := env.MustResolve("dir/f").Ino; now == was["dir/f"] {
		t.Fatalf("another file of the name got the inode %d of the one that is gone", now)
	}
}

func TestRestartServesFromDatabase(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	dir := env.Emu.Mkdir(env.Emu.Root(), "dir")
	env.Emu.WriteFile(dir, "f", []byte("x"))
	env.Start()
	env.Emu.ResetRequests()

	env.Restart()
	if n := len(env.Emu.Requests()); n != 0 {
		t.Fatalf("restart made %d requests to Drive", n)
	}
	env.Srv.Close()
	if got := env.Names("dir"); !slices.Equal(got, []string{"f"}) {
		t.Fatalf("with Drive down dir lists %q", got)
	}

	env.Restart()
	if got := env.Names("dir"); !slices.Equal(got, []string{"f"}) {
		t.Fatalf("after a start with Drive down dir lists %q", got)
	}
	if a := env.MustResolve("dir/f"); a.Size != 1 {
		t.Fatalf("with Drive down dir/f is %+v", a)
	}
}
