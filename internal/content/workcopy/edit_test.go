//go:build testhooks

package workcopy_test

import (
	"bytes"
	"context"
	"testing"
	"testing/synctest"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestPartialWritesFetchOnlyTheirEdgePages(t *testing.T) {
	t.Parallel()
	env, content := fstest.FromDrive(t, 1<<20, 90)
	fstest.ChangedUnfetched(t, env)
	fh := fstest.OpenWriter(t, env, "f.bin", 0)
	want := append([]byte(nil), content...)

	patch := testenv.RandomBytes(100, 91)
	fstest.Write(t, env, fh, 5000, patch)
	copy(want[5000:], patch)
	fstest.RequireRanges(t, env, "bytes=4096-8191")

	env.Emu.ResetRequests()
	patch = testenv.RandomBytes(10000, 92)
	fstest.Write(t, env, fh, 10000, patch)
	copy(want[10000:], patch)
	fstest.RequireRanges(t, env, "bytes=8192-12287", "bytes=16384-20479")

	env.Emu.ResetRequests()
	fstest.Write(t, env, fh, 6000, []byte("again"))
	copy(want[6000:], "again")
	fstest.RequireRanges(t, env)

	env.FS.Files.Release(fh)
	fstest.UploadAll(t, env)
	if f := fstest.InDrive(t, env, "f.bin"); fstest.Md5Of(f.Content) != fstest.Md5Of(want) {
		t.Fatal("Drive holds other bytes than the edited file")
	}
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, want) {
		t.Fatal("the edited file reads back different")
	}
}

func TestWholePagesAndAppendsFetchNothing(t *testing.T) {
	t.Parallel()

	env, content := fstest.FromDrive(t, 64<<10+100, 93)
	fstest.ChangedUnfetched(t, env)
	fh := fstest.OpenWriter(t, env, "f.bin", 0)
	want := append([]byte(nil), content...)
	pages := testenv.RandomBytes(8192, 94)
	fstest.Write(t, env, fh, 16384, pages)
	copy(want[16384:], pages)
	fstest.Write(t, env, fh, int64(len(want)), []byte("appended"))
	want = append(want, "appended"...)
	fstest.Write(t, env, fh, int64(len(want))+100000, []byte("past a gap"))
	want = append(want, make([]byte, 100000)...)
	want = append(want, "past a gap"...)
	fstest.RequireRanges(t, env)
	env.FS.Files.Release(fh)

	env.Restart()
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, want) {
		t.Fatal("the appended file reads different")
	}
	fstest.UploadAll(t, env)
	if f := fstest.InDrive(t, env, "f.bin"); fstest.Md5Of(f.Content) != fstest.Md5Of(want) {
		t.Fatal("Drive holds other bytes than the appended file")
	}
}

func TestBytesOfADownloadUnderWayAreHolesInTheWorkingCopy(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		env, content := fstest.FromDrive(t, 256<<10, 118)

		env.Emu.StallMedia(5000)
		fh := fstest.OpenFile(t, env, "f.bin")
		defer env.FS.Files.Release(fh)
		read := make(chan struct{})
		go func() {
			defer close(read)

			_, _ = env.FS.Files.Read(context.Background(), fh, 0, make([]byte, 64<<10))
		}()

		testenv.WaitUntil(t, func() bool { return fstest.Du(t, env) >= 2*4096 })
		fstest.ChangedUnfetched(t, env)
		env.Emu.StallMedia(-1)
		<-read
		if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, content) {
			t.Fatal("the file changed here reads other bytes than its Drive version")
		}
		fstest.UploadAll(t, env)
		if f := fstest.InDrive(t, env, "f.bin"); fstest.Md5Of(f.Content) != fstest.Md5Of(content) {
			t.Fatal("Drive holds other bytes than the file had")
		}
	})
}

func TestHalfWrittenPagesOfABrokenDownloadAreFetchedAgain(t *testing.T) {
	t.Parallel()
	env, content := fstest.FromDrive(t, 256<<10, 109)

	env.Emu.Media.CutMedia(-1, 5000)
	fh := fstest.OpenWriter(t, env, "f.bin", 0)
	if _, err := env.FS.Files.Read(context.Background(), fh, 0, make([]byte, 64<<10)); err == nil {
		t.Fatal("a read with every download broken went through")
	}
	env.Emu.Media.CutMedia(0, 0)
	fstest.Write(t, env, fh, 200000, []byte("edit"))
	want := append([]byte(nil), content...)
	copy(want[200000:], "edit")
	env.FS.Files.Release(fh)
	fstest.UploadAll(t, env)
	if f := fstest.InDrive(t, env, "f.bin"); fstest.Md5Of(f.Content) != fstest.Md5Of(want) {
		t.Fatal("Drive holds other bytes than the edited file")
	}
}
