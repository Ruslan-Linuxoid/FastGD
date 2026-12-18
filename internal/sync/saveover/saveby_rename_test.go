//go:build testhooks

package saveover_test

import (
	"context"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func named(env *testenv.Env, name string) []driveemulator.File {
	var out []driveemulator.File
	for _, f := range env.Emu.All() {
		if f.Name == name {
			out = append(out, f)
		}
	}
	return out
}

func requireSavedOver(t *testing.T, env *testenv.Env, id string) {
	t.Helper()
	if it := fstest.Item(t, env, "doc.txt"); it.ID != id {
		t.Fatalf("doc.txt took the fileId %s, want %s", it.ID, id)
	}
	if f, _ := env.Emu.Get(id); f.Trashed || f.Name != "doc.txt" || string(f.Content) != "saved" {
		t.Fatalf("the file saved over in Drive: trashed %v, named %q, content %q", f.Trashed, f.Name, f.Content)
	}
	if got := len(env.Emu.Revisions(id)); got != 2 {
		t.Fatalf("the file saved over has %d versions, want 2", got)
	}
}

func TestSaveByRenameBeforeTheTempFileGoesKeepsTheFileID(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
		env.Start()
		fstest.ReadAll(t, env, "doc.txt")
		fstest.WriteFile(t, env, "", "doc.tmp", []byte("saved"))
		fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
		fstest.UploadAll(t, env)
		requireSavedOver(t, env, id)
		if got := named(env, "doc.tmp"); len(got) != 0 {
			t.Fatalf("the temporary file came to Drive: %+v", got)
		}
	})
}

func TestSaveByRenameWhileTheTempFileIsCreatedKeepsTheFileID(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
		env.Start()
		fstest.ReadAll(t, env, "doc.txt")
		fstest.WriteFile(t, env, "", "doc.tmp", []byte("saved"))
		release := env.Emu.HoldUploads()
		synced := make(chan struct{})
		go func() {
			env.FS.SyncOnce(context.Background())
			close(synced)
		}()
		testenv.WaitUntil(t, func() bool { return env.Emu.UploadsWaiting() == 1 })
		renamed := make(chan error)
		go func() {
			root := env.MustResolve("").Ino
			renamed <- env.FS.Names.Rename(root, "doc.tmp", root, "doc.txt", 0)
		}()

		time.Sleep(100 * time.Millisecond)
		release()
		if err := <-renamed; err != nil {
			t.Fatalf("rename doc.tmp to doc.txt: %v", err)
		}
		<-synced
		fstest.UploadAll(t, env)
		requireSavedOver(t, env, id)
		if got := named(env, "doc.tmp"); len(got) != 1 || !got[0].Trashed {
			t.Fatalf("the temporary file created in Drive is not in its trash: %+v", got)
		}
	})
}
