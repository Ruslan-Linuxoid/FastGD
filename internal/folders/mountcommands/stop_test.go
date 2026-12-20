package mountcommands

import (
	"context"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func writeNew(t *testing.T, env *testenv.Env, name, content string) {
	t.Helper()
	_, fh, err := env.FS.Files.Create(env.MustResolve("").Ino, name, syscall.O_WRONLY)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.FS.Files.Write(context.Background(), fh, 0, []byte(content)); err != nil {
		t.Fatal(err)
	}
	env.FS.Files.Release(fh)
}

func uploadsComing(env *testenv.Env) <-chan struct{} {
	four := make(chan struct{})
	var came atomic.Int64
	env.Front(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/upload/") && came.Add(1) == 4 {
			close(four)
		}
		env.Emu.ServeHTTP(w, r)
	}))
	return four
}

type enteredSync struct {
	Syncer

	entered chan struct{}
}

func (s enteredSync) SyncNow(ctx context.Context) (int, error) {
	close(s.entered)
	return s.Syncer.SyncNow(ctx)
}

func TestStopWithTheUploadsTakenReachesTheDrain(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	for _, name := range []string{"long0.bin", "long1.bin", "long2.bin", "long3.bin"} {
		writeNew(t, env, name, "long upload")
	}
	env.Clock.Advance(time.Minute)

	release := sync.OnceFunc(env.Emu.HoldUploads())
	defer release()
	four := uploadsComing(env)
	held := make(chan struct{})
	go func() {
		_, _ = env.FS.SyncNow(context.Background())
		close(held)
	}()
	<-four
	writeNew(t, env, "late.txt", "late")
	env.Clock.Advance(time.Minute)
	path := filepath.Join(t.TempDir(), "control.sock")
	entered := make(chan struct{})
	stop, err := Serve(path, enteredSync{env.FS, entered}, nil, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 1)
	go func() {
		line, _ := ask(path, "sync", 0)
		got <- line
	}()

	<-entered

	stopped, drained := make(chan struct{}), make(chan struct{})
	go func() {
		stop()
		close(stopped)
		env.FS.Drain(time.Second)
		close(drained)
	}()
	<-stopped
	<-drained
	if line := <-got; !strings.HasPrefix(line, "error ") {
		t.Fatalf("a sync that the stop called off answered %q, want an error", line)
	}
	release()
	<-held
}
