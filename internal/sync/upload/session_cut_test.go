//go:build testhooks

package upload_test

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func slowSecondChunk(env *testenv.Env) <-chan struct{} {
	reading := make(chan struct{})
	var once sync.Once
	set := fstest.AtStep(env, strconv.Itoa(fstest.SessionFrom))
	set(func() {
		set(nil)
		env.Emu.SetUploadPace(0, 4<<20)
		env.Front(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/upload/") {
				r.Body = readTold{r.Body, func() { once.Do(func() { close(reading) }) }}
			}
			env.Emu.ServeHTTP(w, r)
		}))
	})
	return reading
}

type readTold struct {
	io.ReadCloser

	told func()
}

func (b readTold) Read(p []byte) (int, error) {
	b.told()
	return b.ReadCloser.Read(p)
}

func upToFirstChunk(t *testing.T, env *testenv.Env, content []byte, reading <-chan struct{}) {
	t.Helper()
	fstest.WriteFile(t, env, "", "f.bin", content)
	env.Clock.Advance(20 * time.Minute)
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		env.FS.SyncOnce(ctx)
		close(done)
	}()
	select {
	case <-reading:
	case <-done:
		t.Fatalf("the round ended before the second chunk, after %+v", fstest.UploadsSeen(t, env))
	}
	if got := len(fstest.UploadsSeen(t, env).Chunks); got != 2 {
		t.Fatalf("Drive reads a chunk with %d chunks noted, not 2", got)
	}
	stop()
	<-done
	env.Emu.SetUploadPace(0, 0)
}

func TestAnUploadCalledOffInTheMiddleOfAChunkGoesOnAfterRestart(t *testing.T) {
	t.Parallel()

	env := testenv.New(t)
	reading := slowSecondChunk(env)
	fstest.SmallSessions(env)
	env.Start()
	content := testenv.RandomBytes(fstest.SessionFrom+8<<20, 54)
	upToFirstChunk(t, env, content, reading)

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
