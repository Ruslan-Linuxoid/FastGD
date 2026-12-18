//go:build testhooks

package filesystem_test

import (
	"bytes"
	"context"
	"net/http"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestOpenRefusesFolders(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Emu.Mkdir(env.Emu.Root(), "d")
	env.Start()
	_, err := env.FS.Files.Open(context.Background(), env.MustResolve("d").Ino, syscall.O_RDONLY)
	testenv.RequireErrno(t, err, syscall.EISDIR)
}

func TestReadWithDriveDownIsEIO(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Emu.WriteFile(env.Emu.Root(), "f", []byte("hello"))
	env.Start()
	fh, err := env.FS.Files.Open(context.Background(), env.MustResolve("f").Ino, syscall.O_RDONLY)
	if err != nil {
		t.Fatal(err)
	}
	env.Emu.SetOffline(true)
	_, err = env.FS.Files.Read(context.Background(), fh, 0, make([]byte, 5))
	testenv.RequireErrno(t, err, syscall.EIO)
}

func TestReadOfADownloadGoneSilentIsEIO(t *testing.T) {
	env := testenv.New(t)
	content := testenv.RandomBytes(256<<10, 130)
	env.Emu.WriteFile(env.Emu.Root(), "f", content)
	env.Start()
	fh, err := env.FS.Files.Open(context.Background(), env.MustResolve("f").Ino, syscall.O_RDONLY)
	if err != nil {
		t.Fatal(err)
	}
	defer env.FS.Files.Release(fh)
	env.Emu.StallMedia(10 << 10)
	start := time.Now()
	_, err = env.FS.Files.Read(context.Background(), fh, 0, make([]byte, 128<<10))
	testenv.RequireErrno(t, err, syscall.EIO)

	if took := time.Since(start); took < 900*time.Millisecond || took > 5*time.Second {
		t.Fatalf("the read failed after %v, want about a second", took)
	}

	if !env.Drive.Offline() {
		t.Fatal("after the silence the client does not count the network as down")
	}
	env.Emu.SetOffline(true)
	var mu sync.Mutex
	tries := map[string]int{}
	env.Front(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("alt") == "media" {
			mu.Lock()
			tries[r.Header.Get("Range")]++
			mu.Unlock()
		}
		env.Emu.ServeHTTP(w, r)
	}))
	_, err = env.FS.Files.Read(context.Background(), fh, 0, make([]byte, 128<<10))
	testenv.RequireErrno(t, err, syscall.EIO)
	mu.Lock()
	for rng, n := range tries {
		if n > 1 {
			t.Fatalf("the read after the silence tried the bytes %s %d times, want once", rng, n)
		}
	}
	mu.Unlock()

	env.Emu.SetOffline(false)
	env.Emu.StallMedia(-1)
	if got := fstest.MustRead(t, env, fh, 0, 256<<10); !bytes.Equal(got, content) {
		t.Fatal("after the silence the file reads different")
	}
}
