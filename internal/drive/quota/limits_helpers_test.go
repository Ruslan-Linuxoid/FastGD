//go:build testhooks

package quota_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func requireChunkRefusalShown(t *testing.T, env *testenv.Env, logged string) {
	t.Helper()
	if u := fstest.UploadsSeen(t, env); len(u.Chunks) != 1 || u.Status != 0 {
		t.Fatalf("after the refusal of a chunk the upload went on as %+v, want one chunk and no question", u)
	}
	if len(env.Logs("Drive takes no more uploads")) == 0 || len(env.Logs(logged)) == 0 {
		t.Fatalf("the refusal by %q is not in the log", logged)
	}
	requireReadOnly(t, env, 1)
	st := fstest.ReadStatus(t, env)
	if len(st.Failing) != 1 || st.Failing[0].Path != "My Drive/big.bin" ||
		!strings.Contains(st.Failing[0].LastError, logged) {
		t.Fatalf("status shows the failing upload as %+v", st.Failing)
	}
}

func requireUploadResumesAfterRefusal(t *testing.T, env *testenv.Env, content []byte) {
	t.Helper()
	env.Emu.ResetRequests()
	fstest.UploadAll(t, env)
	if u := fstest.UploadsSeen(t, env); u.Sessions != 0 {
		t.Fatalf("after the refusal lifted the upload went as %+v, want the session it had", u)
	}
	if f := fstest.InDrive(t, env, "big.bin"); fstest.Md5Of(f.Content) != fstest.Md5Of(content) {
		t.Fatal("after the refusal lifted the file went up different")
	}
}

func refuseChunk(t *testing.T, env *testenv.Env, refuse func(on bool)) []byte {
	t.Helper()
	fstest.SmallSessions(env)
	env.Start()
	content := testenv.RandomBytes(fstest.SessionFrom+fstest.Mib, 95)
	fstest.WriteFile(t, env, "", "big.bin", content)
	env.Emu.Limits.RefuseUploadsOnChunks(true)
	refuse(true)
	env.Emu.ResetRequests()
	env.Clock.Advance(20 * time.Minute)
	env.FS.SyncOnce(context.Background())
	return content
}
