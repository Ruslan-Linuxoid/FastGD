//go:build testhooks

package filesystem_test

import (
	"bytes"
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func goneMidRead(t *testing.T, env *testenv.Env, seed uint64) []byte {
	t.Helper()
	it := fstest.Item(t, env, "f.bin")
	next := testenv.RandomBytes(fstest.MixedSize, seed)
	env.Emu.Media.CutMedia(1, fstest.MixedSize/2)
	env.Emu.Media.OnMediaCut(func() {
		env.Emu.Media.OnMediaCut(nil)
		env.Emu.Update(it.ID, func(f *driveemulator.File) { f.Content = next })
		env.Emu.Items.DeleteRevision(it.ID, it.Rev)
	})
	if _, err := fstest.TryRead(env, fstest.OpenFile(t, env, "f.bin"), fstest.MixedSize); err == nil {
		t.Fatal("scenario not built: the read whose revision went passed")
	}
	return next
}

func gets(env *testenv.Env, id string) int {
	n := 0
	for _, r := range env.Emu.Requests() {
		if r.Method == http.MethodGet && r.Path == "/drive/v3/files/"+id && r.Query.Get("alt") != "media" {
			n++
		}
	}
	return n
}

func TestRunReadsAnewAFileWhoseRevisionWent(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		env.Emu.WriteFile(env.Emu.Root(), "f.bin", testenv.RandomBytes(fstest.MixedSize, 1880))
		env.Start()
		ctx, stop := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			env.FS.Run(ctx)
			close(done)
		}()
		t.Cleanup(func() {
			stop()
			<-done
		})
		synctest.Wait()
		next := goneMidRead(t, env, 1881)
		fstest.TickBothClocks(env, 2*time.Second)
		synctest.Wait()
		if fstest.Item(t, env, "f.bin").MD5 != fstest.Md5Of(next) {
			t.Fatal("two seconds after the revision went the item does not know the new version")
		}
	})
}

func TestAReadingAnewTheNetworkFailedGoesAgain(t *testing.T) {
	t.Parallel()
	env, _ := fstest.FromDrive(t, fstest.MixedSize, 1882)
	next := goneMidRead(t, env, 1883)
	env.Emu.SetOffline(true)
	env.FS.ReadGone(context.Background())
	env.Emu.SetOffline(false)
	if fstest.Item(t, env, "f.bin").MD5 == fstest.Md5Of(next) {
		t.Fatal("scenario not built: the reading anew passed with the network down")
	}
	env.Emu.ResetRequests()
	env.FS.ReadGone(context.Background())
	if n := gets(env, fstest.Item(t, env, "f.bin").ID); n != 0 {
		t.Fatalf("the reading anew went again %d times before its wait", n)
	}

	env.Clock.Advance(time.Second + time.Second/5)
	env.FS.ReadGone(context.Background())
	if fstest.Item(t, env, "f.bin").MD5 != fstest.Md5Of(next) {
		t.Fatal("the reading anew the network failed did not go again")
	}
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, next) {
		t.Fatal("after the reading anew the file reads other bytes than the new version")
	}
}

func TestAReadingAnewWaitsAsLongAsDriveAsked(t *testing.T) {
	t.Parallel()
	env, _ := fstest.FromDrive(t, fstest.MixedSize, 1936)
	next := goneMidRead(t, env, 1937)
	env.Emu.Limits.FailRequests(1<<20, 503, "backendError", time.Minute)
	env.FS.ReadGone(context.Background())
	env.Emu.Limits.FailRequests(0, 0, "", 0)
	if fstest.Item(t, env, "f.bin").MD5 == fstest.Md5Of(next) {
		t.Fatal("scenario not built: the reading anew passed with Drive turning it down")
	}
	env.Emu.ResetRequests()
	env.Clock.Advance(30 * time.Second)
	env.FS.ReadGone(context.Background())
	if n := gets(env, fstest.Item(t, env, "f.bin").ID); n != 0 {
		t.Fatalf("the reading anew went again %d times before the wait Drive asked", n)
	}
	env.Clock.Advance(30 * time.Second)
	env.FS.ReadGone(context.Background())
	if fstest.Item(t, env, "f.bin").MD5 != fstest.Md5Of(next) {
		t.Fatal("the reading anew did not go again after the wait Drive asked")
	}
}

func TestAHeadRevisionDriveDoesNotGiveIsToldOnce(t *testing.T) {
	t.Parallel()
	env, content := fstest.FromDrive(t, 64<<10, 1884)
	it := fstest.Item(t, env, "f.bin")
	env.Emu.Items.DeleteRevision(it.ID, it.Rev)
	if _, err := fstest.TryRead(env, fstest.OpenFile(t, env, "f.bin"), 64<<10); err == nil {
		t.Fatal("scenario not built: a read of a revision Drive does not give passed")
	}
	env.FS.ReadGone(context.Background())
	env.Emu.ResetRequests()
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, content) {
		t.Fatal("a file whose head revision Drive does not give reads other bytes")
	}
	env.FS.ReadGone(context.Background())
	if n := gets(env, it.ID); n != 0 {
		t.Fatalf("a read of the head revision Drive does not give sent %d readings anew", n)
	}
	if n := len(env.Logs("Drive names as the head of a file a revision it does not give")); n != 1 {
		t.Fatalf("the log tells of the revision Drive does not give %d times, want once", n)
	}
}

func TestARevisionDriveRefusesTheAccountReadsByTheFileID(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	content := testenv.RandomBytes(4<<20, 1938)
	env.Emu.Put(driveemulator.File{ID: "shared000002", Name: "shared.bin", Parents: []string{env.Emu.Root()},
		Content: content, Rights: driveemulator.Rights{CannotReadRevisions: true}})
	env.Start()
	if err := env.FS.Close(); err != nil {
		t.Fatal(err)
	}
	env.FS = nil

	rev := env.Emu.Revisions("shared000002")[0].ID
	if err := fstest.ExecSQL(filepath.Join(env.Dir, "meta.db"),
		`UPDATE items SET rev = '`+rev+`' WHERE id = 'shared000002'`); err != nil {
		t.Fatal(err)
	}
	env.Tune = func(o *filesystem.Options) { o.FieldsMark = "another set" }
	env.Emu.SetOffline(true)
	env.Start()
	env.Emu.SetOffline(false)
	env.Emu.ResetRequests()
	fh := fstest.OpenFile(t, env, "shared.bin")
	defer env.FS.Files.Release(fh)
	for _, off := range []int{0, len(content) - 4096} {
		if got := fstest.MustRead(t, env, fh, int64(off), 4096); !bytes.Equal(got, content[off:off+4096]) {
			t.Fatalf("a file whose revision Drive refuses the account reads other bytes at %d", off)
		}
	}
	revs := 0
	for _, r := range env.Emu.Requests() {
		if strings.Contains(r.Path, "/revisions/") {
			revs++
		}
	}
	if n := len(fstest.MediaRanges(env)); revs != 1 || n < 3 {
		t.Fatalf("%d of %d downloads asked for the revision, want one of three or more", revs, n)
	}
	if n := len(env.Logs("Drive refuses the account a revision of a file")); n != 1 {
		t.Fatalf("the log told of the refused revision %d times, want once", n)
	}
}

func TestARevisionRefusedMidwayGoesByTheFileIDAtTheNextDownload(t *testing.T) {
	t.Parallel()
	env, content := fstest.FromDrive(t, 1<<20, 1940)
	id := fstest.Item(t, env, "f.bin").ID
	env.Emu.Media.CutMedia(1, 100<<10)
	env.Emu.Media.OnMediaCut(func() {
		env.Emu.Update(id, func(f *driveemulator.File) { f.CannotReadRevisions = true })
	})
	fh := fstest.OpenFile(t, env, "f.bin")
	defer env.FS.Files.Release(fh)
	env.Emu.ResetRequests()
	_, _ = fstest.TryRead(env, fh, 1<<20)

	if got := fstest.MediaRanges(env); len(got) != 2 {
		t.Fatalf("the read asked Drive for %v, want the revision and its rest after the cut", got)
	}
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, content) {
		t.Fatal("after a revision refused midway the file reads other bytes")
	}
}
