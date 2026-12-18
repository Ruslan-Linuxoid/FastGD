//go:build testhooks

package localedits_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
)

func mediaByFileID(env *testenv.Env, id string) int {
	n := 0
	for _, r := range env.Emu.Requests() {
		if r.Query.Get("alt") == "media" && strings.HasSuffix(r.Path, "/files/"+id) {
			n++
		}
	}
	return n
}

func holdHead(t *testing.T, env *testenv.Env) {
	t.Helper()
	it := fstest.Item(t, env, "f.bin")
	env.Emu.Items.DeleteRevision(it.ID, it.Rev)
	fh := fstest.OpenFile(t, env, "f.bin")
	_, err := fstest.TryRead(env, fh, 4096)
	env.FS.Files.Release(fh)
	if err == nil {
		t.Fatal("scenario not built: a read of a revision Drive does not give passed")
	}
	env.FS.ReadGone(context.Background())
	if n := len(env.Logs("Drive names as the head of a file a revision it does not give")); n != 1 {
		t.Fatalf("scenario not built: the core holds no head revision, the log told %d times", n)
	}
}

func TestBaseFromARevisionDriveDoesNotGiveTakesNoOtherVersion(t *testing.T) {
	t.Parallel()
	for _, sealed := range []bool{false, true} {
		for _, held := range []bool{false, true} {
			name := map[bool]string{false: "open", true: "sealed"}[sealed] + ", " +
				map[bool]string{false: "refused", true: "held"}[held]
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				requireNoOtherVersion(t, sealed, held)
			})
		}
	}
}

func requireNoOtherVersion(t *testing.T, sealed, held bool) {
	t.Helper()
	env := testenv.New(t)
	want := testenv.RandomBytes(256<<10, 360)
	var key *encryption.Key
	if sealed {
		key = fstest.SealedInDrive(t, env, want)

		env.Emu.Update(env.Emu.Root(), func(f *driveemulator.File) {
			f.AppProperties = map[string]string{"fastgdSealFolder": "1"}
		})
	} else {
		env.Emu.WriteFile(env.Emu.Root(), "f.bin", want)
	}
	env.Start()
	if held {
		holdHead(t, env)
	}
	fstest.ChangedUnfetched(t, env)
	patch := testenv.RandomBytes(4096, 361)
	fh := fstest.OpenWriter(t, env, "f.bin", 0)
	fstest.Write(t, env, fh, 8192, patch)
	env.FS.Files.Release(fh)
	copy(want[8192:], patch)
	other := testenv.RandomBytes(256<<10, 362)
	inDrive := other
	if sealed {
		var b bytes.Buffer
		if _, err := key.Seal(&b, bytes.NewReader(other)); err != nil {
			t.Fatal(err)
		}
		inDrive = b.Bytes()
	}
	id := fstest.Item(t, env, "f.bin").ID
	env.Emu.Update(id, func(f *driveemulator.File) {
		f.Content = inDrive
		f.CannotReadRevisions = !held
	})
	env.Emu.ResetRequests()
	env.FS.FillBases(context.Background())
	if n := mediaByFileID(env, id); n != 0 || len(revisionCalls(env)) == 0 {
		t.Fatalf("the base was fetched by the fileId %d times, by the revision with %v", n, revisionCalls(env))
	}
	fstest.UploadAll(t, env)
	requireOutcome(t, env, held)

	shown := other
	env.Emu.SetOffline(true)
	fh = fstest.OpenFile(t, env, "f.bin")
	defer env.FS.Files.Release(fh)
	got := make([]byte, 4096)
	if n, err := env.FS.Files.Read(context.Background(), fh, 100000, got); err == nil &&
		!bytes.Equal(got[:n], shown[100000:100000+n]) {
		t.Fatal("the file reads bytes of another version than the one it shows")
	}
}

func requireOutcome(t *testing.T, env *testenv.Env, held bool) {
	t.Helper()
	shelved := len(env.Logs("Drive does not give the parts of its version that a file changed here lacks"))
	lost := len(env.Logs("the Drive version the change is based on cannot be fetched any more: Drive deleted revision"))
	it := fstest.Item(t, env, "f.bin")
	if shelved != 1 || (lost > 0) != held || it.Dirty {
		t.Fatalf("held %v: the local version went to Lost and Found %d times, the base was lost %d times, "+
			"the file stays changed here %v", held, shelved, lost, it.Dirty)
	}
}
