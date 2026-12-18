//go:build testhooks

package saveover_test

import (
	"bytes"
	"context"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/saveover"
)

func holdUploadOfDoc(t *testing.T, env *testenv.Env) (release func(), done chan struct{}) {
	t.Helper()
	env.Start()
	fh := fstest.OpenWriter(t, env, "doc.txt", syscall.O_TRUNC)
	fstest.Write(t, env, fh, 0, []byte("edited here"))
	env.FS.Files.Release(fh)
	release = env.Emu.HoldUploads()
	done = make(chan struct{})
	go func() {
		env.FS.SyncOnce(context.Background())
		close(done)
	}()
	testenv.WaitUntil(t, func() bool { return env.Emu.UploadsWaiting() == 1 })
	return release, done
}

func requireRenamedOver(t *testing.T, env *testenv.Env, src, id string, content []byte) {
	t.Helper()
	if f, _ := env.Emu.Get(src); f.Trashed || f.Name != "doc.txt" || !bytes.Equal(f.Content, content) {
		t.Fatalf("the renamed file: trashed %v, named %q, %d bytes; want doc.txt of %d", f.Trashed, f.Name,
			len(f.Content), len(content))
	}
	if f, _ := env.Emu.Get(id); !f.Trashed {
		t.Fatal("the file renamed over is out of Drive's trash")
	}
}

func TestAFileNotHereRenamedOverAFileBeingUploadedIsRenamed(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
		theirs := testenv.RandomBytes(64<<10, 4771)
		other := env.Emu.WriteFile(env.Emu.Root(), "other.txt", theirs)
		release, done := holdUploadOfDoc(t, env)
		fstest.Rename(t, env, "", "other.txt", "", "doc.txt")
		requireSwapsWait(t, env, 0)
		release()
		<-done
		fstest.UploadAll(t, env)
		requireRenamedOver(t, env, other, id, theirs)
	})
}

func TestAFileLackingItsBaseRenamedOverAFileBeingUploadedIsRenamed(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
		want := testenv.RandomBytes(256<<10, 4772)
		other := env.Emu.WriteFile(env.Emu.Root(), "f.bin", want)
		release, done := holdUploadOfDoc(t, env)
		fstest.ChangedUnfetched(t, env)
		fstest.Rename(t, env, "", "f.bin", "", "doc.txt")
		requireSwapsWait(t, env, 0)
		release()
		<-done
		env.FS.FillBases(context.Background())
		fstest.UploadAll(t, env)
		requireRenamedOver(t, env, other, id, want)
	})
}

func TestAFileNotHereTakingThePlaceOfASwapThatWaitsIsRenamed(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		theirs := testenv.RandomBytes(64<<10, 4773)
		other := env.Emu.WriteFile(env.Emu.Root(), "other.txt", theirs)
		id, release, done := saveOverUpload(t, env)
		fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
		fstest.Rename(t, env, "", "other.txt", "", "doc.txt")
		requireSwapsWait(t, env, 1)
		env.FS.FinishSwaps(t.Context())
		requireSwapsWait(t, env, 0)
		release()
		<-done
		fstest.UploadAll(t, env)
		requireRenamedOver(t, env, other, id, theirs)
	})
}

func TestASwapThatWaitsLongTellsOfItselfOnce(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id, release, done := saveOverUpload(t, env)
		fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
		requireSwapsWait(t, env, 1)
		const told = "waits to become its content"
		env.FS.FinishSwaps(t.Context())
		if err := env.FS.AgeSwaps(saveover.WarnTries - 3); err != nil {
			t.Fatal(err)
		}
		env.FS.FinishSwaps(t.Context())
		if got := env.Logs(told); len(got) != 0 {
			t.Fatalf("the log tells of the swap before %d tries: %q", saveover.WarnTries, got)
		}
		for range 5 {
			env.FS.FinishSwaps(t.Context())
		}
		if got := env.Logs(told); len(got) != 1 {
			t.Fatalf("the log tells of the swap %d times, want once: %q", len(got), got)
		}
		release()
		<-done
		fstest.UploadAll(t, env)
		requireSwappedAfterUpload(t, env, id)
	})
}

func TestASavedFileThatCannotBeLookedAtIsRenamedOverAFileAtRest(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
		theirs := testenv.RandomBytes(64<<10, 4801)
		other := env.Emu.WriteFile(env.Emu.Root(), "other.txt", theirs)
		env.Start()
		fstest.ReadClosed(t, env, "other.txt")
		env.FS.FailSwapLooks(fstest.Item(t, env, "other.txt").Ino, -1)
		fstest.Rename(t, env, "", "other.txt", "", "doc.txt")
		requireSwapsWait(t, env, 0)
		if got := env.Logs("its content cannot be looked at"); len(got) != 1 {
			t.Fatalf("the log tells of the rename that is not swapped %d times, want once: %q", len(got), got)
		}
		fstest.UploadAll(t, env)
		requireRenamedOver(t, env, other, id, theirs)
	})
}

func TestASwapThatWaitsAndCannotLookAtTheSavedFileTellsOnce(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
		theirs := testenv.RandomBytes(64<<10, 4803)
		other := env.Emu.WriteFile(env.Emu.Root(), "other.txt", theirs)
		release, done := holdUploadOfDoc(t, env)
		fstest.WriteFile(t, env, "", "doc.tmp", []byte("saved"))
		fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")

		fstest.ReadClosed(t, env, "other.txt")
		fstest.Rename(t, env, "", "other.txt", "", "doc.txt")
		env.FS.FailSwapLooks(fstest.Item(t, env, "doc.txt").Ino, 1)
		const told = "finish a swap"
		for range 3 {
			env.FS.FinishSwaps(t.Context())
			if got := env.Logs(told); len(got) != 1 {
				t.Fatalf("the log tells of the failed try %d times, want once: %q", len(got), got)
			}
		}
		requireSwapsWait(t, env, 1)
		release()
		<-done
		fstest.UploadAll(t, env)
		requireRenamedOver(t, env, id, other, theirs)
	})
}

func TestASwapWhoseSavedFileCannotBeReadTellsOnce(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		_, release, done := saveOverUpload(t, env)
		fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
		fstest.FailReads(env, fstest.Item(t, env, "doc.txt").Ino, "saveover.Pass.files", -1)()

		env.FS.FinishSwaps(t.Context())
		env.FS.FinishSwaps(t.Context())
		if err := env.FS.AgeSwaps(saveover.WarnTries - 3); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			env.FS.FinishSwaps(t.Context())
		}
		if got := env.Logs("finish a swap"); len(got) != 1 {
			t.Fatalf("the log tells of the failed tries %d times, want once: %q", len(got), got)
		}
		if got := env.Logs("waits to become its content"); len(got) != 1 {
			t.Fatalf("the log tells of the long swap %d times, want once: %q", len(got), got)
		}
		requireSwapsWait(t, env, 1)
		release()
		<-done
	})
}

func TestACancelledTryOfASwapThatWaitsKeepsIt(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
		theirs := testenv.RandomBytes(64<<10, 4802)
		other := env.Emu.WriteFile(env.Emu.Root(), "other.txt", theirs)
		release, done := holdUploadOfDoc(t, env)
		fstest.ReadClosed(t, env, "other.txt")
		fstest.Rename(t, env, "", "other.txt", "", "doc.txt")
		requireSwapsWait(t, env, 1)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		env.FS.FinishSwaps(ctx)
		requireSwapsWait(t, env, 1)
		release()
		<-done
		fstest.UploadAll(t, env)
		requireRenamedOver(t, env, id, other, theirs)
	})
}
