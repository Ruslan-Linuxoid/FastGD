//go:build testhooks

package contentcache_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestDirtyFilesAreNeverEvicted(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)

	env.CacheSize = 1536 * fstest.Kib
	content := fstest.Files(env, 4, 400*fstest.Kib)
	env.Start()

	fstest.ReadAll(t, env, "f0")
	fh := fstest.OpenWriter(t, env, "f0", 0)
	fstest.Write(t, env, fh, 10, []byte("edit"))
	env.FS.Files.Release(fh)
	edited := append([]byte(nil), content[0]...)
	copy(edited[10:], "edit")
	created := testenv.RandomBytes(400*fstest.Kib, 210)
	fstest.WriteFile(t, env, "", "new.bin", created)
	for i := 1; i < 4; i++ {
		fstest.ReadAll(t, env, "f"+string(rune('0'+i)))
	}
	if got := fstest.ReadAll(t, env, "f0"); !bytes.Equal(got, edited) {
		t.Fatal("the edited file lost bytes to eviction")
	}
	if got := fstest.ReadAll(t, env, "new.bin"); !bytes.Equal(got, created) {
		t.Fatal("the new file lost bytes to eviction")
	}
}

func TestDirtyFilesPastTheLimitWarnAndWritesGoOn(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.CacheSize = fstest.Mib
	env.Start()
	fstest.WriteFile(t, env, "", "big.bin", testenv.RandomBytes(2*fstest.Mib, 211))
	env.FS.WarnDirtyOver()
	env.FS.WarnDirtyOver()
	warned := func() int { return len(env.Logs("dirty files take more than the cache limit")) }
	if warned() != 1 {
		t.Fatalf("crossing the limit warns %d times", warned())
	}
	env.Clock.Advance(10 * time.Minute)
	env.FS.WarnDirtyOver()
	if warned() != 2 {
		t.Fatalf("ten minutes past the limit warn %d times in all", warned())
	}
}

func TestRoomFollowsAChangeInDriveAfterARestart(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		fstest.Files(env, 1, 512*fstest.Kib)
		env.Start()
		fstest.ReadClosed(t, env, "f0")
		env.Restart()

		if used := env.FS.CacheUsed(); used != 512*fstest.Kib+4*fstest.Kib {
			t.Fatalf("after a restart the cache counts %d bytes", used)
		}
		id := fstest.Item(t, env, "f0").ID
		env.Emu.Update(id, func(f *driveemulator.File) { f.Content = testenv.RandomBytes(512*fstest.Kib, 230) })
		fstest.Poll(t, env)
		if used := env.FS.CacheUsed(); used != 0 {
			t.Fatalf("the cached version changed in Drive and the cache still counts %d bytes", used)
		}
	})
}

func TestAnEditedFileUploadedAfterARestartIsCountedWhole(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		fstest.Files(env, 1, 512*fstest.Kib)
		env.Start()
		fstest.ReadClosed(t, env, "f0")
		fh := fstest.OpenWriter(t, env, "f0", 0)
		fstest.Write(t, env, fh, 100, []byte("edit"))
		env.FS.Files.Release(fh)
		env.Restart()
		fstest.UploadAll(t, env)
		if used := env.FS.CacheUsed(); used != 512*fstest.Kib+4*fstest.Kib {
			t.Fatalf("the uploaded file is counted as %d bytes", used)
		}
	})
}

func TestStartNeedsAFifthOfTheSpaceAtLeastTheLeastLimitThroughTheMount(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.CacheSize = 2 << 30
	env.Tune = func(o *filesystem.Options) {
		o.Room.MinLimit = 1 << 30
		o.Room.Disk = fstest.DiskFunc(func() (int64, error) { return 4 << 30, nil })
	}
	_, err := env.Open()
	if err == nil || !strings.Contains(err.Error(), "less than the least cache") {
		t.Fatalf("a start with a fifth of 4 GiB, less than 1 GiB, got %v", err)
	}
}
