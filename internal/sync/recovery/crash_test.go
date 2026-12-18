//go:build testhooks

package recovery_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestLostAnswerToAnUpdateOfAnEditedFileIsSettled(t *testing.T) {
	env, content := fstest.FromDrive(t, 3<<20, 700)
	fh := fstest.OpenWriter(t, env, "f.bin", 0)
	fstest.Write(t, env, fh, 1<<20, []byte("edit"))
	env.FS.Files.Release(fh)
	copy(content[1<<20:], "edit")
	env.Emu.Uploads.LoseUploadAnswers(1000)
	env.Clock.Advance(20 * time.Minute)
	env.FS.SyncOnce(context.Background())
	if f := fstest.InDrive(t, env, "f.bin"); !bytes.Equal(f.Content, content) {
		t.Fatal("scenario not built: Drive did not take the content")
	}
	if it := fstest.Item(t, env, "f.bin"); !it.Dirty {
		t.Fatal("scenario not built: the file is clean with its answer lost")
	}
	env.Emu.Uploads.LoseUploadAnswers(0)
	env.Emu.ResetRequests()
	fstest.UploadAll(t, env)
	it := fstest.Item(t, env, "f.bin")
	if it.Dirty || it.LastError != "" || it.Base != 0 || it.MD5 != fstest.Md5Of(content) {
		t.Fatalf("the file is dirty %v, base %d, error %q", it.Dirty, it.Base, it.LastError)
	}
	if u := fstest.UploadsSeen(t, env); u.Simple != 0 {
		t.Fatalf("the content Drive had went up %d times more", u.Simple)
	}
	fstest.RequireNoLost(t, env)
}

func deleteDatabase(t *testing.T, env *testenv.Env) {
	t.Helper()
	if err := env.FS.Close(); err != nil {
		t.Fatal(err)
	}
	env.FS = nil
	dbs, _ := filepath.Glob(filepath.Join(env.Dir, "meta.db*"))
	for _, p := range dbs {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
}

func TestContentTheDatabaseDoesNotKnowIsCleanCache(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		env.CacheSize = fstest.Mib
		fstest.Files(env, 2, 600*fstest.Kib)
		env.Start()
		content := testenv.RandomBytes(300*fstest.Kib, 710)
		fstest.WriteFile(t, env, "", "only here.bin", content)
		id := fstest.Item(t, env, "only here.bin").ID
		deleteDatabase(t, env)
		env.Start()
		lies := fstest.ContentFile(env, id)
		if kept, err := os.ReadFile(lies); err != nil || !bytes.Equal(kept, content) {
			t.Fatalf("the content of the file the database lost does not lie where it did: %v", err)
		}
		if _, err := os.Lstat(filepath.Join(filesystem.ContentDir(env.Dir), ".orphans")); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("the cache has a folder for content kept aside: %v", err)
		}
		if used := env.FS.CacheUsed(); used < 300*fstest.Kib || used > 320*fstest.Kib {
			t.Fatalf("the cache counts %d bytes, the content the database does not know takes 300 KiB", used)
		}

		fstest.ReadClosed(t, env, "f0")
		fstest.ReadClosed(t, env, "f1")
		fstest.TickBothClocks(env, time.Minute)
		if _, err := os.Lstat(lies); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("with the cache over its limit the content the database does not know stays: %v", err)
		}
		if used := env.FS.CacheUsed(); used > fstest.Mib {
			t.Fatalf("the cache counts %d bytes, over its limit", used)
		}
	})
}

func TestContentAnOlderBuildKeptAsideIsCleanCache(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		env.CacheSize = fstest.Mib
		fstest.Files(env, 2, 600*fstest.Kib)
		aside := filepath.Join(filesystem.ContentDir(env.Dir), ".orphans")
		if err := os.MkdirAll(aside, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"some-file-id", "some-file-id.1"} {
			if err := os.WriteFile(filepath.Join(aside, name), testenv.RandomBytes(100*fstest.Kib, 711), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		env.Start()
		if used := env.FS.CacheUsed(); used < 200*fstest.Kib || used > 220*fstest.Kib {
			t.Fatalf("the cache counts %d bytes, the content kept aside takes 200 KiB", used)
		}
		fstest.ReadClosed(t, env, "f0")
		fstest.ReadClosed(t, env, "f1")
		fstest.TickBothClocks(env, time.Minute)
		if _, err := os.Lstat(aside); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("with the cache over its limit the folder of content kept aside stays: %v", err)
		}
	})
}

func TestItemTakesThePathOfContentNoItemHad(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		env.CacheSize = fstest.Mib
		const id = "abStrayFileID"
		lies := fstest.ContentFile(env, id)
		if err := os.MkdirAll(filepath.Dir(lies), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(lies, testenv.RandomBytes(200*fstest.Kib, 730), 0o600); err != nil {
			t.Fatal(err)
		}
		env.Start()
		if used := env.FS.CacheUsed(); used < 200*fstest.Kib {
			t.Fatalf("scenario not built: the cache counts %d bytes", used)
		}
		content := testenv.RandomBytes(100*fstest.Kib, 731)
		env.Emu.Put(driveemulator.File{ID: id, Name: "came.bin", MimeType: "application/octet-stream",
			Parents: []string{env.Emu.Root()}, Content: content})
		fstest.Poll(t, env)
		if got := fstest.ReadClosed(t, env, "came.bin"); !bytes.Equal(got, content) {
			t.Fatal("the file reads other content than Drive holds")
		}
		if used := env.FS.CacheUsed(); used < 100*fstest.Kib || used > 120*fstest.Kib {
			t.Fatalf("the cache counts %d bytes, the file takes 100 KiB", used)
		}

		fstest.TickBothClocks(env, time.Minute)
		env.Emu.SetOffline(true)
		if got := fstest.ReadClosed(t, env, "came.bin"); !bytes.Equal(got, content) {
			t.Fatal("the content of the file is gone from the cache")
		}
	})
}

func TestDatabaseFromAnOlderCopyGivesNoFileIDTheCacheHolds(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	if err := env.FS.Close(); err != nil {
		t.Fatal(err)
	}
	env.FS = nil
	dbs, _ := filepath.Glob(filepath.Join(env.Dir, "meta.db*"))
	older := map[string][]byte{}
	for _, p := range dbs {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		older[p] = b
	}
	env.Start()

	env.Emu.SetOffline(true)
	taken := map[string]bool{}
	for i := range 5 {
		name := fmt.Sprintf("since %d.bin", i)
		fstest.WriteFile(t, env, "", name, testenv.RandomBytes(3000, uint64(720+i)))
		taken[fstest.Item(t, env, name).ID] = true
	}
	deleteDatabase(t, env)
	for p, b := range older {
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	env.Start()

	for i := range 10 {
		name := fmt.Sprintf("new %d.bin", i)
		content := []byte(name)
		fstest.WriteFile(t, env, "", name, content)
		if id := fstest.Item(t, env, name).ID; taken[id] {
			t.Fatalf("the new file %q got the fileId %s, under which the cache holds other content", name, id)
		}
		if got := fstest.ReadAll(t, env, name); !bytes.Equal(got, content) {
			t.Fatalf("the new file %q reads other content than was written", name)
		}
	}
}

func TestOneBrokenFileDoesNotStopAStart(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	fstest.WriteFile(t, env, "", "broken.bin", []byte("cannot be read at the start"))
	fstest.WriteFile(t, env, "", "fine.bin", []byte("fine"))
	id := fstest.Item(t, env, "broken.bin").ID
	if err := env.FS.Close(); err != nil {
		t.Fatal(err)
	}
	env.FS = nil
	replaceContentWithLoop(t, env, id)
	if _, err := env.Open(); err != nil {
		t.Fatalf("the start fails for one file: %v", err)
	}
	if got := fstest.ReadAll(t, env, "fine.bin"); string(got) != "fine" {
		t.Fatalf("the other file reads %q", got)
	}
	if len(env.Logs("broken.bin")) == 0 {
		t.Fatal("the log does not name the file that could not be recovered")
	}

	fstest.Rounds(env, 2)
	if it := fstest.Item(t, env, "broken.bin"); !it.Dirty || it.LastError == "" {
		t.Fatalf("the file that could not be recovered is dirty %v with error %q", it.Dirty, it.LastError)
	}
	for _, f := range env.Emu.All() {
		if f.Name == "broken.bin" {
			t.Fatalf("Drive holds %d bytes under the name of the file that could not be read", len(f.Content))
		}
	}
}

func replaceContentWithLoop(t *testing.T, env *testenv.Env, id string) {
	t.Helper()

	p := fstest.ContentFile(env, id)
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(p, p); err != nil {
		t.Fatal(err)
	}
}
