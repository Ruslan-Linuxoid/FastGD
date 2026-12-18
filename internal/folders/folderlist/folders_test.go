//go:build testhooks

package folderlist_test

import (
	"errors"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestAPathNamesItsFolder(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	work := env.Emu.Mkdir(env.Emu.Root(), "Work")
	docs := env.Emu.Mkdir(work, "Docs")
	env.Emu.WriteFile(docs, "a.txt", []byte("a"))
	env.Start()
	for path, want := range map[string]string{"My Drive/Work/Docs": docs, "/My Drive/Work/": work,
		drivekinds.MyDriveName: env.Emu.Root(), drivekinds.LostName: filesystem.LostFolder} {
		if id, err := env.FS.FolderAt(path); err != nil || id != want {
			t.Fatalf("%q names %q, %v; want %q", path, id, err, want)
		}
	}
	if _, err := env.FS.FolderAt("My Drive/Work/Docs/a.txt"); !errors.Is(err, filesystem.ErrNotFolder) {
		t.Fatalf("a file names a folder: %v", err)
	}
	for _, path := range []string{"", drivekinds.SharedWithMeName} {
		if _, err := env.FS.FolderAt(path); !errors.Is(err, filesystem.ErrNotFolder) {
			t.Fatalf("%q, a folder of the root of the mount, names a folder of Drive: %v", path, err)
		}
	}
	if _, err := env.FS.FolderAt("My Drive/Work/None"); !errors.Is(err, syscall.ENOENT) {
		t.Fatalf("a path the mount does not show: %v", err)
	}
	if _, err := env.FS.Files.Mkdir(env.MustResolve("Work").Ino, "New"); err != nil {
		t.Fatal(err)
	}
	if _, err := env.FS.FolderAt("My Drive/Work/New"); !errors.Is(err, filesystem.ErrNoFileID) {
		t.Fatalf("a folder Drive has not taken yet: %v", err)
	}
}

func TestAFolderIsFollowedByItsFileID(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	work := env.Emu.Mkdir(env.Emu.Root(), "Work")
	docs := env.Emu.Mkdir(work, "Docs")
	env.Start()
	was, err := env.FS.Folder(docs)
	if err != nil || was.Path != "My Drive/Work/Docs" || was.Gone != "" {
		t.Fatalf("the folder is %+v, %v", was, err)
	}
	env.Emu.Update(docs, func(f *driveemulator.File) { f.Name, f.Parents = "Papers", []string{env.Emu.Root()} })
	fstest.Poll(t, env)
	now, err := env.FS.Folder(docs)
	if err != nil || now != (folderlist.Folder{Path: "My Drive/Papers", Ino: was.Ino}) {
		t.Fatalf("after the move the folder is %+v, %v; it was %+v", now, err, was)
	}
}

func TestAFolderGoneFromTheMountSaysWhy(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		gone func(e *driveemulator.Emulator, work, docs string)
		want string
	}{
		"trashed":        {func(e *driveemulator.Emulator, _, docs string) { trash(e, docs) }, filesystem.GoneTrash},
		"under a trash":  {func(e *driveemulator.Emulator, work, _ string) { trash(e, work) }, filesystem.GoneTrash},
		"deleted":        {func(e *driveemulator.Emulator, _, docs string) { e.Delete(docs) }, filesystem.GoneDeleted},
		"parent deleted": {func(e *driveemulator.Emulator, work, _ string) { e.Delete(work) }, filesystem.GoneDeleted},
		"left My Drive": {func(e *driveemulator.Emulator, _, docs string) {
			e.TellParentless(driveemulator.ParentlessShown)
			e.Update(docs, func(f *driveemulator.File) { f.Parents = nil })
		}, filesystem.GoneDeleted},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env := testenv.New(t)
			work := env.Emu.Mkdir(env.Emu.Root(), "Work")
			docs := env.Emu.Mkdir(work, "Docs")
			env.Start()
			c.gone(env.Emu, work, docs)
			fstest.Poll(t, env)
			if got, err := env.FS.Folder(docs); err != nil || got.Gone != c.want {
				t.Fatalf("the folder is %+v, %v; want gone as %q", got, err, c.want)
			}
		})
	}
}

func trash(e *driveemulator.Emulator, id string) {
	e.Update(id, func(f *driveemulator.File) { f.Trashed = true })
}

func TestLostAndFoundIsAFolderEvenWhenNotThere(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id, _ := fstest.Report(t, env)
	got, err := env.FS.Folder(filesystem.LostFolder)
	if err != nil || got != (folderlist.Folder{Path: drivekinds.LostName}) {
		t.Fatalf("Lost and Found with nothing in it is %+v, %v", got, err)
	}
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = []byte("theirs") })
	fstest.Poll(t, env)
	got, err = env.FS.Folder(filesystem.LostFolder)
	want := folderlist.Folder{Path: drivekinds.LostName, Ino: env.MustResolve(fstest.LostTop).Ino}
	if err != nil || got != want {
		t.Fatalf("Lost and Found after a conflict is %+v, %v; want %+v", got, err, want)
	}
}
