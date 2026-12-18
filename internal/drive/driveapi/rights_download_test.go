//go:build testhooks

package driveapi_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveupload"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"google.golang.org/api/googleapi"
)

func TestDriveRefusesWhatTheRightsDeny(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	ctx := context.Background()
	root := env.Emu.Root()
	closed := env.Emu.Put(driveemulator.File{Name: "closed", MimeType: driveemulator.MimeFolder, Parents: []string{root},
		Rights: driveemulator.Rights{CannotRemoveChildren: true}})
	inside := env.Emu.Put(driveemulator.File{Name: "in.txt", MimeType: "text/plain", Parents: []string{closed}})
	id := fstest.Foreign(env, "theirs.txt", func(f *driveemulator.File) {
		f.CannotModify, f.CannotTrash, f.CannotRename = true, true, true
	})
	calls := map[string]func() error{
		"content": func() error {
			_, err := driveupload.New(env.Drive).UpdateContent(ctx, id, "text/plain", time.Now(), 4,
				func() io.Reader { return strings.NewReader("mine") })
			return err
		},
		"time": func() error {
			_, err := env.Drive.UpdateMeta(ctx, id, driveapi.MetaUpdate{Name: "theirs.txt", Modified: time.Now()})
			return err
		},
		"trash": func() error {
			_, err := env.Drive.UpdateMeta(ctx, id, driveapi.MetaUpdate{Trashed: true})
			return err
		},
		"rename": func() error {
			_, err := env.Drive.UpdateMeta(ctx, id, driveapi.MetaUpdate{Name: "mine.txt"})
			return err
		},
		"move out": func() error {
			_, err := env.Drive.UpdateMeta(ctx, inside, driveapi.MetaUpdate{OldParent: closed, NewParent: root})
			return err
		},
	}
	for name, call := range calls {
		var gerr *googleapi.Error
		if err := call(); !errors.As(err, &gerr) || gerr.Code != 403 {
			t.Fatalf("%s against the rights got %v, want 403", name, err)
		}
	}
}

func TestFileThatMayNotBeDownloadedRefusesReads(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	fstest.Foreign(env, "open.txt", func(*driveemulator.File) {})
	closed := fstest.Foreign(env, "closed.txt", func(f *driveemulator.File) { f.CannotDownload = true })
	later := fstest.Foreign(env, "later.txt", func(*driveemulator.File) {})
	env.Start()
	if a, b := env.MustResolve("open.txt"), env.MustResolve("closed.txt"); a.Mode != b.Mode || a.Size != b.Size {
		t.Fatalf("the file that may not be downloaded shows the mode %o and %d bytes, the other %o and %d", b.Mode, b.Size,
			a.Mode, a.Size)
	}
	env.Emu.ResetRequests()
	for _, flags := range []uint32{syscall.O_RDONLY, syscall.O_RDWR} {
		_, err := env.FS.Files.Open(context.Background(), env.MustResolve("closed.txt").Ino, flags)
		testenv.RequireErrno(t, err, syscall.EACCES)
	}
	if got := env.Emu.Requests(); len(got) != 0 {
		t.Fatalf("Drive got %d requests for a file that may not be downloaded, the first %+v", len(got), got[0])
	}
	if got := fstest.ReadAll(t, env, "open.txt"); string(got) != "theirs" {
		t.Fatalf("the other file reads %q", got)
	}

	env.Emu.Update(later, func(f *driveemulator.File) { f.CannotDownload = true })
	env.Emu.Update(closed, func(f *driveemulator.File) { f.CannotDownload = false })
	fstest.Poll(t, env)
	if got := fstest.ReadAll(t, env, "closed.txt"); string(got) != "theirs" {
		t.Fatalf("after the owner allowed the download the file reads %q", got)
	}
	_, err := env.FS.Files.Open(context.Background(), env.MustResolve("later.txt").Ino, syscall.O_RDONLY)
	testenv.RequireErrno(t, err, syscall.EACCES)

	testenv.RequireErrno(t, env.FS.Files.Truncate(context.Background(),
		env.MustResolve("later.txt").Ino, 3), syscall.EACCES)
	_, err = env.FS.Files.Open(context.Background(), env.MustResolve("later.txt").Ino, syscall.O_WRONLY)
	testenv.RequireErrno(t, err, syscall.EACCES)
	fh, err := env.FS.Files.Open(context.Background(), env.MustResolve("later.txt").Ino, syscall.O_WRONLY|syscall.O_TRUNC)
	if err != nil {
		t.Fatalf("a write that starts the file anew: %v", err)
	}
	fstest.Write(t, env, fh, 0, []byte("mine"))
	env.FS.Files.Release(fh)
	if got := fstest.ReadAll(t, env, "later.txt"); string(got) != "mine" {
		t.Fatalf("the file written anew reads %q", got)
	}
}

func TestDriveRefusesTheDownloadTheOwnerForbids(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id := fstest.Foreign(env, "closed.txt", func(f *driveemulator.File) { f.CannotDownload = true })
	err := env.Drive.Stream(context.Background(), id, 0, 6, func([]byte) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "cannotDownloadFile") {
		t.Fatalf("the download of a file that may not be downloaded ended with %v", err)
	}
}
