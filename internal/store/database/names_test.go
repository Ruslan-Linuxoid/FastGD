//go:build testhooks

package database_test

import (
	"context"
	"fmt"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func dupName(n int) string { return fmt.Sprintf("IMG (%d).jpg", n) }

func TestEachDuplicateIsItsOwnFile(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	ids := fstest.Dups(env)
	env.Start()
	for i, name := range []string{"IMG.jpg", dupName(1), dupName(2)} {
		want := []string{"oldest", "middle", "newest"}[i]
		if got := fstest.ReadAll(t, env, name); string(got) != want {
			t.Fatalf("%s reads %q, want %q", name, got, want)
		}
	}

	if err := env.FS.Files.Truncate(context.Background(), env.MustResolve(dupName(2)).Ino, 3); err != nil {
		t.Fatal(err)
	}

	fstest.Rename(t, env, "", dupName(1), "", "middle.jpg")
	fstest.UploadAll(t, env)
	if got := env.Names(""); !slices.Equal(got, []string{dupName(2), "IMG.jpg", "middle.jpg"}) {
		t.Fatalf("after the rename of a duplicate the root lists %q", got)
	}
	if f, _ := env.Emu.Get(ids[1]); f.Name != "middle.jpg" || string(f.Content) != "middle" {
		t.Fatalf("the renamed middle duplicate is %q with %q in Drive", f.Name, f.Content)
	}
	for id, want := range map[string]string{ids[0]: "oldest", ids[2]: "new"} {
		if f, _ := env.Emu.Get(id); f.Name != "IMG.jpg" || string(f.Content) != want {
			t.Fatalf("a duplicate is %q with %q in Drive, want IMG.jpg with %q", f.Name, f.Content, want)
		}
	}
}

func TestDuplicatesKeepTheirNumbersWhenOneLeaves(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		ids := fstest.Dups(env)
		env.Start()
		rec := &fstest.Recorder{}
		env.FS.SetNotifier(rec)
		root := env.MustResolve("").Ino

		if err := env.FS.Names.Unlink(root, "IMG.jpg"); err != nil {
			t.Fatal(err)
		}
		if got := env.Names(""); !slices.Equal(got, []string{dupName(1), dupName(2)}) {
			t.Fatalf("after removing the oldest the root lists %q", got)
		}
		if got := fstest.ReadAll(t, env, dupName(1)); string(got) != "middle" {
			t.Fatalf("%s reads %q, want the middle one", dupName(1), got)
		}
		_, err := env.Resolve("IMG.jpg")
		testenv.RequireErrno(t, err, syscall.ENOENT)

		testenv.WaitUntil(t, func() bool { return fstest.Heard(rec, root, "IMG.jpg") })

		env.Emu.Update(ids[1], func(f *driveemulator.File) { f.Trashed = true })
		fstest.Poll(t, env)
		if got := env.Names(""); !slices.Equal(got, []string{dupName(2)}) {
			t.Fatalf("after Drive trashed the middle one the root lists %q", got)
		}
		fstest.UploadAll(t, env)
		env.Restart()
		if got := env.Names(""); !slices.Equal(got, []string{dupName(2)}) {
			t.Fatalf("after a restart the root lists %q", got)
		}
		if got := fstest.ReadAll(t, env, dupName(2)); string(got) != "newest" {
			t.Fatalf("%s reads %q, want the newest one", dupName(2), got)
		}

		for _, c := range []string{"fourth", "fifth"} {
			env.Emu.WriteFile(env.Emu.Root(), "IMG.jpg", []byte(c))
			fstest.Poll(t, env)
		}
		for name, want := range map[string]string{"IMG.jpg": "fourth", dupName(1): "fifth", dupName(2): "newest"} {
			if got := fstest.ReadAll(t, env, name); string(got) != want {
				t.Fatalf("%s reads %q, want %q", name, got, want)
			}
		}
	})
}

func TestNumberOfADuplicateStaysOutOfDrive(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	emu := env.Emu
	put := func(name, content string, age time.Duration) string {
		return emu.Put(driveemulator.File{
			Name: name, MimeType: "text/plain", Parents: []string{emu.Root()},
			Content: []byte(content), Created: testenv.Epoch().Add(-age),
		})
	}
	put("a.txt", "first", 3*time.Hour)
	dup := put("a.txt", "duplicate", 2*time.Hour)
	realFile := put("a (1).txt", "real", time.Hour)
	env.Start()
	for name, want := range map[string]string{"a.txt": "first", "a (1).txt": "real", "a (2).txt": "duplicate"} {
		if got := fstest.ReadAll(t, env, name); string(got) != want {
			t.Fatalf("%s reads %q, want %q; the root lists %q", name, got, want, env.Names(""))
		}
	}

	fstest.Mkdir(t, env, "", "sub")
	fstest.Rename(t, env, "", "a (2).txt", "sub", "a (2).txt")
	if got := env.Names("sub"); !slices.Equal(got, []string{"a.txt"}) {
		t.Fatalf("the moved duplicate shows as %q in a folder where its name is free", got)
	}
	fstest.Rename(t, env, "", "a (1).txt", "sub", "a (1).txt")
	fstest.UploadAll(t, env)
	if f, _ := emu.Get(dup); f.Name != "a.txt" {
		t.Fatalf("the moved duplicate is %q in Drive, want its own name", f.Name)
	}
	if f, _ := emu.Get(realFile); f.Name != "a (1).txt" {
		t.Fatalf("the file of a numbered name is %q in Drive after its move", f.Name)
	}
	if got := env.Names("sub"); !slices.Equal(got, []string{"a (1).txt", "a.txt"}) {
		t.Fatalf("the folder of the two moved lists %q", got)
	}
}

func TestSlashInNamesGoesToDriveAsSlash(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	fstest.WriteFile(t, env, "", "a／b.txt", []byte("x"))
	fstest.Mkdir(t, env, "", "1／2")
	fstest.UploadAll(t, env)
	fstest.InDrive(t, env, "a/b.txt")
	fstest.InDrive(t, env, "1/2")
	fstest.Rename(t, env, "", "a／b.txt", "", "c／d.txt")
	fstest.UploadAll(t, env)
	fstest.InDrive(t, env, "c/d.txt")
	if got := env.Names(""); !slices.Equal(got, []string{"1／2", "c／d.txt"}) {
		t.Fatalf("root lists %q", got)
	}
}

func TestRenamingTheEarliestDuplicateTellsTheKernel(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		fstest.Dups(env)
		env.Start()
		rec := &fstest.Recorder{}
		env.FS.SetNotifier(rec)
		root := env.MustResolve("").Ino
		fstest.Rename(t, env, "", "IMG.jpg", "", "first.jpg")
		if got := fstest.ReadAll(t, env, dupName(1)); string(got) != "middle" {
			t.Fatalf("%s reads %q after the rename", dupName(1), got)
		}
		_, err := env.Resolve("IMG.jpg")
		testenv.RequireErrno(t, err, syscall.ENOENT)
		testenv.WaitUntil(t, func() bool { return fstest.Heard(rec, root, "IMG.jpg", "first.jpg") })
	})
}

func TestGroupsOfOneDriveNameAreToldApart(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	emu := env.Emu
	doc := emu.Put(driveemulator.File{Name: "R", MimeType: "application/vnd.google-apps.document",
		Parents: []string{emu.Root()}})
	file := emu.WriteFile(emu.Root(), "R", []byte("x"))
	env.Start()
	if got := env.Names(""); !slices.Equal(got, []string{"R", "R.gdoc"}) {
		t.Fatalf("root lists %q", got)
	}
	root := env.MustResolve("").Ino
	rec := &fstest.Recorder{}
	env.FS.SetNotifier(rec)
	emu.Update(doc, func(f *driveemulator.File) { f.Trashed = true })
	emu.Update(file, func(f *driveemulator.File) { f.Trashed = true })
	fstest.Poll(t, env)
	if !fstest.Heard(rec, root, "R", "R.gdoc") {
		t.Fatalf("the kernel was told of %q", rec.Entries)
	}
}

func TestNamesThatAreNotUTF8AreRefused(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	root := env.MustResolve("").Ino
	fstest.WriteFile(t, env, "", "файл.txt", []byte("x"))
	fstest.UploadAll(t, env)
	env.Emu.ResetRequests()
	for _, bad := range []string{"\xff.txt", "половина \xd0", "a\xc3\x28b"} {
		_, _, err := env.FS.Files.Create(root, bad, syscall.O_WRONLY)
		testenv.RequireErrno(t, err, syscall.EILSEQ)
		_, err = env.FS.Files.Mkdir(root, bad)
		testenv.RequireErrno(t, err, syscall.EILSEQ)
		testenv.RequireErrno(t, env.FS.Names.Rename(root, "файл.txt", root, bad, 0), syscall.EILSEQ)
	}
	if got := env.Names(""); !slices.Equal(got, []string{"файл.txt"}) {
		t.Fatalf("after the refused names the root lists %q", got)
	}
	fstest.UploadAll(t, env)
	if content, metadata := fstest.Uploads(env); content+metadata != 0 {
		t.Fatalf("the refused names sent %d requests to Drive", content+metadata)
	}
	fstest.Mkdir(t, env, "", "папка／с косой")
	fstest.Rename(t, env, "", "файл.txt", "папка／с косой", "ещё один.txt")
	fstest.UploadAll(t, env)
	fstest.InDrive(t, env, "папка/с косой", "ещё один.txt")
}
