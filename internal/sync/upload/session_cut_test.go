//go:build testhooks

package upload_test

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func upToFirstChunk(t *testing.T, env *testenv.Env, content []byte) {
	t.Helper()
	env.Emu.SetUploadPace(0, 4<<20)
	fstest.WriteFile(t, env, "", "f.bin", content)
	fstest.ChunksUpTo(t, env, 1<<20)
	env.Emu.SetUploadPace(0, 0)
}

func TestAnUploadCalledOffInTheMiddleOfAChunkGoesOnAfterRestart(t *testing.T) {
	t.Parallel()

	env := testenv.New(t)
	fstest.SmallSessions(env)
	env.Start()
	content := testenv.RandomBytes(fstest.SessionFrom+8<<20, 54)
	upToFirstChunk(t, env, content)

	if it := fstest.Item(t, env, "f.bin"); it.Attempts != 0 || it.LastError != "" {
		t.Fatalf("the upload called off counts %d failed tries, the last %q", it.Attempts, it.LastError)
	}

	env.Restart()
	held := env.Emu.SessionBytes()
	env.Emu.ResetRequests()
	fstest.UploadAll(t, env)
	u := fstest.UploadsSeen(t, env)
	if u.Sessions != 0 || u.Status == 0 || len(u.Chunks) == 0 || u.Chunks[0] != held {
		t.Fatalf("after the restart the upload went as %+v, want the session to go on from %d", u, held)
	}
	if f := fstest.InDrive(t, env, "f.bin"); fstest.Md5Of(f.Content) != fstest.Md5Of(content) {
		t.Fatal("the file went up different")
	}
}
