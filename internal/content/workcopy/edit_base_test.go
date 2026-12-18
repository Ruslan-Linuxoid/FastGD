//go:build testhooks

package workcopy_test

import (
	"bytes"
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestWriteIntoAFileChangedHereDoesNotWaitForItsBase(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		content := fstest.StartWith(env, 2<<20, 97)
		fstest.ChangedUnfetched(t, env)

		env.Emu.SetMediaDelay(time.Second)
		fh := fstest.OpenWriter(t, env, "f.bin", 0)
		start := time.Now()
		fstest.Write(t, env, fh, 1<<20, testenv.RandomBytes(64<<10, 98))
		if took := time.Since(start); took > 500*time.Millisecond {
			t.Fatalf("a write of whole pages took %v", took)
		}
		want := append([]byte(nil), content...)
		copy(want[1<<20:], testenv.RandomBytes(64<<10, 98))
		env.FS.Files.Release(fh)
		env.Emu.SetMediaDelay(0)
		fstest.UploadAll(t, env)
		if f := fstest.InDrive(t, env, "f.bin"); fstest.Md5Of(f.Content) != fstest.Md5Of(want) {
			t.Fatal("Drive holds other bytes than the edited file")
		}
	})
}

func TestFirstWriteAfterAChangeInDriveBuildsOnTheNewVersion(t *testing.T) {
	t.Parallel()
	env, _ := fstest.FromDrive(t, 64<<10, 115)

	fh := fstest.OpenWriter(t, env, "f.bin", 0)
	id := fstest.Item(t, env, "f.bin").ID
	changed := testenv.RandomBytes(100<<10, 116)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = changed })
	fstest.Poll(t, env)
	fstest.Write(t, env, fh, 50000, []byte("edit"))
	want := append([]byte(nil), changed...)
	copy(want[50000:], "edit")
	env.FS.Files.Release(fh)
	fstest.UploadAll(t, env)
	if f := fstest.InDrive(t, env, "f.bin"); fstest.Md5Of(f.Content) != fstest.Md5Of(want) {
		t.Fatalf("Drive holds %d bytes, want the new version of %d with the edit", len(f.Content), len(want))
	}
}

func TestAFetchForAWriteHoldsUpNoOtherFile(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		fstest.StartWith(env, 64<<10, 117)
		fstest.WriteFile(t, env, "", "other.txt", []byte("other"))
		env.Emu.SetMediaDelay(time.Second)
		fh := fstest.OpenWriter(t, env, "f.bin", 0)
		wrote := make(chan error)
		go func() {
			_, err := env.FS.Files.Write(context.Background(), fh, 100, []byte("needs its page"))
			wrote <- err
		}()
		testenv.WaitUntil(t, func() bool { return len(fstest.MediaRanges(env)) > 0 })
		start := time.Now()
		env.FS.SyncOnce(context.Background())
		if took := time.Since(start); took > 500*time.Millisecond {
			t.Fatalf("uploads waited %v for a write's fetch", took)
		}
		if err := <-wrote; err != nil {
			t.Fatal(err)
		}
		env.FS.Files.Release(fh)
	})
}

func TestFirstWriteOvertakenByAPollBuildsOnOneVersion(t *testing.T) {
	t.Parallel()
	for name, size := range map[string]int{"longer": 200 << 10, "shorter": 40 << 10} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				env, _ := fstest.FromDrive(t, 100<<10, 120)
				fh := fstest.OpenWriter(t, env, "f.bin", 0)
				id := fstest.Item(t, env, "f.bin").ID
				changed := testenv.RandomBytes(size, 121)

				env.Emu.SetMediaDelay(time.Second)
				wrote := make(chan error)
				go func() {
					_, err := env.FS.Files.Write(context.Background(), fh, 10000, []byte("edit"))
					wrote <- err
				}()
				testenv.WaitUntil(t, func() bool { return len(fstest.MediaRanges(env)) > 0 })
				env.Emu.Update(id, func(f *driveemulator.File) { f.Content = changed })
				fstest.Poll(t, env)
				env.Emu.SetMediaDelay(0)
				if err := <-wrote; err != nil {
					t.Fatal(err)
				}
				env.FS.Files.Release(fh)
				want := append([]byte(nil), changed...)
				copy(want[10000:], "edit")
				if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, want) {
					t.Fatalf("the file reads %d bytes, want the new version of %d with the edit", len(got), len(want))
				}
				fstest.UploadAll(t, env)
				if f := fstest.InDrive(t, env, "f.bin"); fstest.Md5Of(f.Content) != fstest.Md5Of(want) {
					t.Fatalf("Drive holds %d bytes, want the new version of %d with the edit", len(f.Content), len(want))
				}
			})
		})
	}
}
