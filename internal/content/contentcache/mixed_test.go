//go:build testhooks

package contentcache_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestResumedDownloadKeepsToItsRevision(t *testing.T) {
	t.Parallel()
	env, old := fstest.FromDrive(t, fstest.MixedSize, 1355)
	rev := fstest.Item(t, env, "f.bin").Rev
	next := fstest.SwapAtCut(env, fstest.Item(t, env, "f.bin").ID, 1356)
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, old) {
		t.Fatal("the resumed download gives other bytes than the version it started with")
	}
	for _, r := range env.Emu.Requests() {
		if r.Query.Get("alt") == "media" && !strings.HasSuffix(r.Path, "/revisions/"+rev) {
			t.Fatalf("a piece of the file came from %s, not from the revision %s", r.Path, rev)
		}
	}
	fstest.Poll(t, env)
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, next) {
		t.Fatal("after the poll a read gives other bytes than the new version")
	}
}

func TestRevisionGoneMidDownloadReadsTheFileAnew(t *testing.T) {
	t.Parallel()
	env, _ := fstest.FromDrive(t, fstest.MixedSize, 1357)
	it := fstest.Item(t, env, "f.bin")
	next := testenv.RandomBytes(fstest.MixedSize, 1358)
	env.Emu.Media.CutMedia(1, fstest.MixedSize/2)
	env.Emu.Media.OnMediaCut(func() {
		env.Emu.Media.OnMediaCut(nil)
		env.Emu.Update(it.ID, func(f *driveemulator.File) { f.Content = next })
		env.Emu.Items.DeleteRevision(it.ID, it.Rev)
	})
	fh := fstest.OpenFile(t, env, "f.bin")
	_, err := env.FS.Files.Read(context.Background(), fh, 0, make([]byte, fstest.MixedSize))
	env.FS.Files.Release(fh)
	if err == nil {
		t.Fatal("scenario not built: the read whose revision went passed")
	}
	if fstest.Item(t, env, "f.bin").MD5 == fstest.Md5Of(next) {
		t.Fatal("scenario not built: the item knew the new version before Run read it anew")
	}
	env.FS.ReadGone(context.Background())
	if fstest.Item(t, env, "f.bin").MD5 != fstest.Md5Of(next) {
		t.Fatal("after the revision went, the item does not know the new version")
	}
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, next) {
		t.Fatal("after the revision went, a read gives other bytes than the new version")
	}
}

func TestResumedDownloadOfANewVersionLeavesNoMix(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		env, _ := fstest.FromDrive(t, fstest.MixedSize, 1350)
		fstest.WithoutRevision(t, env)
		next := fstest.SwapAtCut(env, fstest.Item(t, env, "f.bin").ID, 1351)
		fstest.ReadAll(t, env, "f.bin")
		testenv.WaitUntil(t, func() bool { return fstest.Item(t, env, "f.bin").MD5 == fstest.Md5Of(next) })
		if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, next) {
			t.Fatal("after the mix was found, a read gives other bytes than the new version")
		}
		if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, next) {
			t.Fatal("the new version is not what the cache holds")
		}
	})
}

func TestResumedDownloadOfTheSameVersionAsksNothingMore(t *testing.T) {
	t.Parallel()
	env, content := fstest.FromDrive(t, fstest.MixedSize, 1352)
	env.Emu.Media.CutMedia(1, fstest.MixedSize/2)
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, content) {
		t.Fatal("the resumed download gives other bytes")
	}
	if n := len(env.Emu.Requests()); n != 2 {
		t.Fatalf("a download cut once went to Drive with %d requests, want the download and its resume", n)
	}
	if err := env.FS.CheckCache(context.Background(), fstest.Item(t, env, "f.bin").Item); err != nil {
		t.Fatal(err)
	}
	env.Emu.ResetRequests()
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, content) || fstest.MediaGets(env) != 0 {
		t.Fatalf("after the check the file gives other bytes %v or goes to Drive %d times", !bytes.Equal(got, content),
			fstest.MediaGets(env))
	}
}

func TestFirstWriteOnAMixedBaseSendsNoMix(t *testing.T) {
	t.Parallel()
	env, _ := fstest.FromDrive(t, fstest.MixedSize, 1353)
	fstest.WithoutRevision(t, env)
	next := fstest.SwapAtCut(env, fstest.Item(t, env, "f.bin").ID, 1354)
	fh, err := env.FS.Files.Open(context.Background(), env.MustResolve("f.bin").Ino, syscall.O_WRONLY)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.FS.Files.Write(context.Background(), fh, 100, []byte("edit")); err != nil {
		t.Fatal(err)
	}
	env.FS.Files.Release(fh)
	fstest.UploadAll(t, env)
	want := bytes.Clone(next)
	copy(want[100:], "edit")
	if !bytes.Equal(fstest.InDrive(t, env, "f.bin").Content, want) {
		t.Fatal("the edit went to Drive on other bytes than those of the new version")
	}
}

func TestAWriteReadingAnewDuringAPollIsInterrupted(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		env, _ := fstest.FromDrive(t, fstest.MixedSize, 1911)
		fstest.WithoutRevision(t, env)
		id := fstest.Item(t, env, "f.bin").ID
		fstest.SwapAtCut(env, id, 1912)
		fh, err := env.FS.Files.Open(context.Background(), env.MustResolve("f.bin").Ino, syscall.O_WRONLY)
		if err != nil {
			t.Fatal(err)
		}
		defer env.FS.Files.Release(fh)
		release := env.FS.HoldPoll()
		var once sync.Once
		defer once.Do(release)
		env.Emu.ResetRequests()
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() {
			_, err := env.FS.Files.Write(ctx, fh, 100, []byte("edit"))
			done <- err
		}()

		for deadline := time.Now().Add(10 * time.Second); fstest.MetaGets(env, id) == 0; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("scenario not built: the write did not read the file anew")
			}
		}
		cancel()
		select {
		case err := <-done:
			if !errors.Is(err, syscall.EINTR) {
				t.Fatalf("the interrupted write got %v, want EINTR", err)
			}
		case <-time.After(2 * time.Second):
			once.Do(release)
			t.Logf("once the poll was over the write got %v", <-done)
			t.Fatal("the interrupted write waited for the poll")
		}
	})
}
