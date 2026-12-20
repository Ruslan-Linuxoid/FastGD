//go:build testhooks

package upload_test

import (
	"bytes"
	"fmt"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

func makeKeyedTree(t *testing.T, env *testenv.Env) []string {
	t.Helper()
	paths := make([]string, 0, 13)
	paths = append(paths, "tree")
	fstest.Mkdir(t, env, "", "tree")
	for i := range 6 {
		dir := fmt.Sprintf("d%d", i)
		fstest.Mkdir(t, env, "tree", dir)
		fstest.WriteFile(t, env, "tree/"+dir, "f.txt", fmt.Appendf(nil, "content %d", i))
		paths = append(paths, "tree/"+dir, "tree/"+dir+"/f.txt")
	}
	for _, p := range paths {
		if it := fstest.Item(t, env, p); !drivekinds.IsLocalKey(it.ID) || it.RExists {
			t.Fatalf("%s is made under %q, known in Drive %v; want a key of its own", p, it.ID, it.RExists)
		}
	}
	return paths
}

func requireTreeUploaded(t *testing.T, env *testenv.Env, paths []string) {
	t.Helper()
	env.Emu.SetOffline(false)
	fstest.UploadAll(t, env)
	for i := range 6 {
		dir := fmt.Sprintf("d%d", i)
		f := fstest.InDrive(t, env, "tree", dir, "f.txt")
		if want := fmt.Sprintf("content %d", i); string(f.Content) != want {
			t.Fatalf("Drive holds %q in %s, want %q", f.Content, dir, want)
		}
		it := fstest.Item(t, env, "tree/"+dir+"/f.txt")
		if it.ID != f.ID || drivekinds.IsLocalKey(it.ID) || it.Dirty {
			t.Fatalf("the file of %s has the fileId %q here and %q in Drive, dirty %v", dir, it.ID, f.ID, it.Dirty)
		}
	}
	for _, p := range paths {
		if it := fstest.Item(t, env, p); drivekinds.IsLocalKey(it.ID) || drivekinds.IsLocalKey(it.Parent) {
			t.Fatalf("after the upload %s lives under %q in %q", p, it.ID, it.Parent)
		}
	}
}

func requireHandlesAcrossUpload(t *testing.T, env *testenv.Env, fh, wh uint64) {
	t.Helper()
	if got := fstest.MustRead(t, env, fh, 0, 100); string(got) != "content 5" {
		t.Fatalf("the handle opened before the file took its fileId reads %q", got)
	}

	fstest.Write(t, env, wh, 0, []byte("CONTENT"))
	if got := fstest.MustRead(t, env, wh, 0, 100); string(got) != "CONTENT 4" {
		t.Fatalf("the handle opened for writing before the file took its fileId reads %q", got)
	}
	env.FS.Files.Release(wh)
	fstest.UploadAll(t, env)
	if f := fstest.InDrive(t, env, "tree", "d4", "f.txt"); string(f.Content) != "CONTENT 4" {
		t.Fatalf("Drive holds %q after the write through the handle", f.Content)
	}
}

func requireNothingUnfinished(t *testing.T, env *testenv.Env) {
	t.Helper()
	if left, err := lostfound.Unfinished(env.FS.Store()); err != nil || len(left) != 0 {
		t.Fatalf("changes of fileIds are left unfinished: %v %v", left, err)
	}
	if n, err := env.FS.Rows().CountOps(); err != nil || n != 0 {
		t.Fatalf("%d operations are left after the upload: %v", n, err)
	}
}

func requireReadsAfterRestart(t *testing.T, env *testenv.Env) {
	t.Helper()
	env.Restart()
	for i := range 6 {
		p := fmt.Sprintf("tree/d%d/f.txt", i)
		want := fmt.Sprintf("content %d", i)
		if i == 4 {
			want = "CONTENT 4"
		}
		if got := fstest.ReadAll(t, env, p); string(got) != want {
			t.Fatalf("after a restart %s reads %q", p, got)
		}
	}
}

func TestNewItemsLiveUnderKeysUntilTheyReachDrive(t *testing.T) {
	t.Parallel()
	for name, offline := range map[string]bool{"with the network": false, "without it and with no fileId in store": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				env := testenv.New(t)
				env.Start()
				if offline {
					fstest.DrainIDs(t, env)
				}
				paths := makeKeyedTree(t, env)
				fh := fstest.OpenFile(t, env, "tree/d5/f.txt")
				defer env.FS.Files.Release(fh)
				wh := fstest.OpenWriter(t, env, "tree/d4/f.txt", 0)

				requireTreeUploaded(t, env, paths)
				requireHandlesAcrossUpload(t, env, fh, wh)
				requireNothingUnfinished(t, env)
				requireReadsAfterRestart(t, env)
			})
		})
	}
}

func TestItemsUnderKeysGoToDriveAfterARestart(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	env.Emu.SetOffline(true)
	fstest.Mkdir(t, env, "", "dir")
	fstest.WriteFile(t, env, "dir", "f.txt", []byte("made before the restart"))
	env.Restart()
	for _, p := range []string{"dir", "dir/f.txt"} {
		if it := fstest.Item(t, env, p); !drivekinds.IsLocalKey(it.ID) {
			t.Fatalf("after the restart %s lives under %q, want its key", p, it.ID)
		}
	}
	if got := fstest.ReadAll(t, env, "dir/f.txt"); string(got) != "made before the restart" {
		t.Fatalf("after the restart the file reads %q", got)
	}
	env.Emu.SetOffline(false)
	fstest.UploadAll(t, env)
	f := fstest.InDrive(t, env, "dir", "f.txt")
	it := fstest.Item(t, env, "dir/f.txt")
	if string(f.Content) != "made before the restart" || it.ID != f.ID || it.Dirty {
		t.Fatalf("Drive holds %q under %q, here the file is %q, dirty %v", f.Content, f.ID, it.ID, it.Dirty)
	}
}

func TestFileIsWrittenAndReadWhileItTakesItsFileID(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	ino, wh := fstest.CreateFile(t, env, "", "busy.bin")
	rh := fstest.OpenFile(t, env, "busy.bin")
	defer env.FS.Files.Release(rh)
	written := writes{n: new(atomic.Int64), more: make(chan struct{}, 1)}
	stop := make(chan struct{})
	failed := make(chan error, 1)
	go busyWriter(env, wh, rh, written, stop, failed)
	waitWrites(t, written, failed, 20)
	id, err := env.FS.GiveID(ino)
	if err != nil || drivekinds.IsLocalKey(id) {
		t.Fatalf("the file took the fileId %q: %v", id, err)
	}
	at := written.n.Load()
	waitWrites(t, written, failed, at+20)
	close(stop)
	if err := <-failed; err != nil {
		t.Fatal(err)
	}
	want := make([]byte, written.n.Load())
	for i := range want {
		want[i] = byte(i)
	}
	env.FS.Files.Release(wh)
	if got := fstest.ReadAll(t, env, "busy.bin"); !bytes.Equal(got, want) {
		t.Fatalf("the file reads %d bytes that differ from the %d written", len(got), len(want))
	}
	fstest.UploadAll(t, env)
	if f := fstest.InDrive(t, env, "busy.bin"); f.ID != id || !bytes.Equal(f.Content, want) {
		t.Fatalf("Drive holds %d bytes under %q, want the %d written under %q", len(f.Content), f.ID, len(want), id)
	}
}

func TestItemsMadeWithoutFileIDsAreChangedAsAnyOther(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	doc := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
	env.Start()
	fstest.DrainIDs(t, env)
	fstest.WriteFile(t, env, "", "a.txt", []byte("a"))
	fstest.WriteFile(t, env, "", "gone.txt", []byte("gone"))
	fstest.WriteFile(t, env, "", "doc.tmp", []byte("new"))
	for _, name := range []string{"a.txt", "gone.txt", "doc.tmp"} {
		if !drivekinds.IsLocalKey(fstest.Item(t, env, name).ID) {
			t.Fatalf("scenario not built: %s has a fileId of Drive", name)
		}
	}
	fstest.Rename(t, env, "", "a.txt", "", "b.txt")
	if err := env.FS.Names.Unlink(env.MustResolve("").Ino, "gone.txt"); err != nil {
		t.Fatal(err)
	}

	fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
	if it := fstest.Item(t, env, "doc.txt"); it.ID != doc {
		t.Fatalf("the file saved over a file of Drive has the fileId %q, want Drive's %q", it.ID, doc)
	}
	env.Emu.SetOffline(false)
	fstest.UploadAll(t, env)
	requireDriveHoldsTheEdits(t, env, doc)
	requireNothingTemporaryWentToDrive(t, env)
}
