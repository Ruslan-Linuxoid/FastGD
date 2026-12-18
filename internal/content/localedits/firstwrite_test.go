//go:build testhooks

package localedits_test

import (
	"bytes"
	"context"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

const notNeededSize = 3<<20 + 100

func writeOnce(t *testing.T, env *testenv.Env, flags uint32, off int64, data []byte) {
	t.Helper()
	fh := fstest.OpenWriter(t, env, "f.bin", flags)
	fstest.Write(t, env, fh, off, data)
	env.FS.Files.Release(fh)
}

func requireSentWithoutBase(t *testing.T, env *testenv.Env, want []byte) {
	t.Helper()
	env.FS.FillBases(context.Background())
	if got := env.Emu.Requests(); len(got) != 0 {
		t.Fatalf("Drive was asked %d times for a version that is not needed, the first %+v", len(got), got[0])
	}
	fstest.RequireWholeOffline(t, env, want)
	fstest.UploadAll(t, env)
	fstest.RequireRanges(t, env)
	if f := fstest.InDrive(t, env, "f.bin"); !bytes.Equal(f.Content, want) {
		t.Fatal("Drive holds other content than the file has here")
	}
}

func startWithBase(t *testing.T, seed uint64) (*testenv.Env, []byte) {
	t.Helper()
	env := testenv.New(t)
	content := testenv.RandomBytes(notNeededSize, seed)
	env.Emu.WriteFile(env.Emu.Root(), "f.bin", content)
	env.Start()
	env.Emu.ResetRequests()
	return env, content
}

func TestBaseThatIsNotNeededIsNotFetched(t *testing.T) {
	t.Parallel()
	const size = notNeededSize
	sent := requireSentWithoutBase
	start := startWithBase

	run := func(name string, test func(t *testing.T)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, test)
		})
	}
	run("one write covers the file", func(t *testing.T) {
		env, _ := start(t, 840)
		want := testenv.RandomBytes(size, 841)
		writeOnce(t, env, 0, 0, want)
		sent(t, env, want)
	})
	run("one write covers the file and more", func(t *testing.T) {
		env, _ := start(t, 842)
		want := testenv.RandomBytes(size+5000, 843)
		writeOnce(t, env, 0, 0, want)
		sent(t, env, want)
	})
	run("a new file is saved over it", func(t *testing.T) {
		env, _ := start(t, 844)
		want := testenv.RandomBytes(9000, 845)
		fstest.WriteFile(t, env, "", "f.tmp", want)
		fstest.Rename(t, env, "", "f.tmp", "", "f.bin")
		sent(t, env, want)
	})
	run("truncate to nothing", func(t *testing.T) {
		env, _ := start(t, 846)
		if err := env.FS.Files.Truncate(context.Background(), env.MustResolve("f.bin").Ino, 0); err != nil {
			t.Fatal(err)
		}
		writeOnce(t, env, 0, 2, []byte("new"))
		sent(t, env, []byte("\x00\x00new"))
	})
	run("opened with O_TRUNC", func(t *testing.T) {
		env, _ := start(t, 847)
		writeOnce(t, env, syscall.O_TRUNC, 0, []byte("new"))
		sent(t, env, []byte("new"))
	})
	run("the cache holds all of it", func(t *testing.T) {
		env, want := start(t, 848)
		if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, want) {
			t.Fatal("scenario not built: the file reads different")
		}
		testenv.WaitUntil(t, func() bool { return fstest.Cached(t, env, "f.bin") == size })
		env.Emu.ResetRequests()
		patch := testenv.RandomBytes(5000, 849)
		fh := fstest.OpenWriter(t, env, "f.bin", 0)
		fstest.Write(t, env, fh, 70000, patch)
		copy(want[70000:], patch)
		env.FS.Files.Release(fh)
		sent(t, env, want)
	})
}

func TestFirstWriteWaitsForTheBase(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		content := fstest.StartWith(env, 2<<20, 850)
		env.Emu.SetMediaDelay(time.Second)
		fh := fstest.OpenWriter(t, env, "f.bin", 0)
		patch := testenv.RandomBytes(5000, 851)
		start := time.Now()
		done := make(chan error, 1)
		go func() {
			_, err := env.FS.Files.Write(context.Background(), fh, 1<<20+100, patch)
			done <- err
		}()
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("the write answered before its base came: %v", err)
		default:
		}
		if it := fstest.Item(t, env, "f.bin"); it.Dirty {
			t.Fatal("the file is changed here before its base came")
		}
		if _, err := env.Resolve("f.bin"); err != nil {
			t.Fatal(err)
		}
		if names := env.Names(""); len(names) != 1 {
			t.Fatalf("the root lists %q while the write waits", names)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if took := time.Since(start); took < time.Second {
			t.Fatalf("the write answered after %v, the download takes a second", took)
		}
		copy(content[1<<20+100:], patch)
		env.Emu.SetMediaDelay(0)
		env.Emu.ResetRequests()

		env.FS.FillBases(context.Background())
		if got := env.Emu.Requests(); len(got) != 0 {
			t.Fatalf("after the write Drive was asked %d times, the first %+v", len(got), got[0])
		}
		fstest.RequireWholeOffline(t, env, content)
		env.FS.Files.Release(fh)
		fstest.UploadAll(t, env)
		if f := fstest.InDrive(t, env, "f.bin"); fstest.Md5Of(f.Content) != fstest.Md5Of(content) {
			t.Fatal("Drive holds other bytes than the edited file")
		}
	})
}

func TestFirstWriteFailsWithoutItsBase(t *testing.T) {
	t.Parallel()
	for name, cut := range map[string]func(env *testenv.Env, id string){
		"no network":       func(env *testenv.Env, _ string) { env.Emu.SetOffline(true) },
		"deleted for good": func(env *testenv.Env, id string) { env.Emu.Delete(id) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env, content := fstest.FromDrive(t, 256<<10, 852)
			before := fstest.Item(t, env, "f.bin")
			fh := fstest.OpenWriter(t, env, "f.bin", 0)
			defer env.FS.Files.Release(fh)
			cut(env, before.ID)
			start := time.Now()
			if _, err := env.FS.Files.Write(context.Background(), fh, 8192, make([]byte, 4096)); err != syscall.EIO {
				t.Fatalf("the write got %v, want EIO", err)
			}
			if took := time.Since(start); took > 30*time.Second {
				t.Fatalf("the write failed after %v", took)
			}
			it := fstest.Item(t, env, "f.bin")
			if it.Dirty || it.Base != 0 || it.Size != before.Size || it.MD5 != before.MD5 {
				t.Fatalf("after the write that failed the file is changed here %v, base %d, size %d", it.Dirty, it.Base, it.Size)
			}
			if name == "no network" {
				env.Emu.SetOffline(false)
				if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, content) {
					t.Fatal("the file does not read as its Drive version")
				}
			}
		})
	}
}

func TestMarkOfAFileThatNeedsItsBaseNoMoreIsTakenOff(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	fstest.EditedFromDrive(t, env, 256<<10, 8192, 395)
	id := fstest.Item(t, env, "f.bin").ID
	base := fstest.InDrive(t, env, "f.bin").HeadRevision
	olderMark(t, env, id, base)
	marked := func() bool {
		for _, r := range env.Emu.Revisions(id) {
			if r.ID == base {
				return r.Keep
			}
		}
		t.Fatal("Drive lost the revision")
		return false
	}

	env.FS.UnkeepIdle(context.Background())
	if !marked() {
		t.Fatal("the mark of a file that still waits for its base was taken off")
	}
	if err := env.FS.Names.Unlink(env.MustResolve("").Ino, "f.bin"); err != nil {
		t.Fatal(err)
	}
	fstest.UploadAll(t, env)
	env.FS.UnkeepIdle(context.Background())
	if marked() {
		t.Fatal("the revision of a file removed here stays marked Keep Forever")
	}
	if kept, err := env.FS.Store().Local().KeptRevisions(); err != nil || len(kept) != 0 {
		t.Fatalf("the database still tells of marked revisions %v: %v", kept, err)
	}
}
