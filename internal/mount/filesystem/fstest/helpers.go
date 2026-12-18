//go:build testhooks

package fstest

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"

	_ "modernc.org/sqlite"
)

func CreateFile(t *testing.T, env *testenv.Env, dir, name string) (uint64, uint64) {
	t.Helper()
	a, fh, err := env.FS.Files.Create(env.MustResolve(dir).Ino, name, syscall.O_WRONLY)
	if err != nil {
		t.Fatalf("create %s/%s: %v", dir, name, err)
	}
	return a.Ino, fh
}

func Mkdir(t *testing.T, env *testenv.Env, dir, name string) {
	t.Helper()
	if _, err := env.FS.Files.Mkdir(env.MustResolve(dir).Ino, name); err != nil {
		t.Fatalf("mkdir %s/%s: %v", dir, name, err)
	}
}

func Write(t *testing.T, env *testenv.Env, fh uint64, off int64, data []byte) {
	t.Helper()
	if n, err := env.FS.Files.Write(context.Background(), fh, off, data); err != nil || n != len(data) {
		t.Fatalf("write %d at %d: %d, %v", len(data), off, n, err)
	}
}

func WriteFile(t *testing.T, env *testenv.Env, dir, name string, content []byte) {
	t.Helper()
	_, fh := CreateFile(t, env, dir, name)
	Write(t, env, fh, 0, content)
	env.FS.Files.Release(fh)
}

type Tried struct {
	stored.Item

	Attempts  int
	NextTry   time.Time
	LastError string
}

func Item(t *testing.T, env *testenv.Env, path string) Tried {
	t.Helper()
	it, err := env.FS.Store().ByIno(stored.Ino(env.MustResolve(path).Ino))
	if err != nil {
		t.Fatal(err)
	}
	ops, err := env.FS.Rows().Ops(it.Ino)
	if err != nil {
		t.Fatal(err)
	}
	out := Tried{Item: it}
	if len(ops) > 0 {
		out.Attempts, out.NextTry, out.LastError = ops[0].Attempts, ops[0].NextTry, ops[0].LastError
	}
	return out
}

func UploadAll(t *testing.T, env *testenv.Env) {
	t.Helper()
	for i := 0; ; i++ {
		if i > 30 {
			t.Fatal("uploads never settle")
		}
		env.Clock.Advance(20 * time.Minute)
		if env.FS.SyncOnce(context.Background()) == 0 {
			return
		}
	}
}

func InDrive(t *testing.T, env *testenv.Env, path ...string) driveemulator.File {
	t.Helper()
	found, ok := env.Emu.ByPath(path...)
	if !ok {
		t.Fatalf("Drive has not exactly one item under %q", path)
	}
	return found
}

func Md5Of(b []byte) string {
	sum := md5.Sum(b)
	return hex.EncodeToString(sum[:])
}

func FmtInode(ino uint64, content bool) string { return fmt.Sprintf("%d content=%v", ino, content) }

func Within(t *testing.T, what string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s waits for a lock", what)
	}
}

func OpenFile(t *testing.T, env *testenv.Env, path string) uint64 {
	t.Helper()
	fh, err := env.FS.Files.Open(context.Background(), env.MustResolve(path).Ino, syscall.O_RDONLY)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { env.FS.Files.Release(fh) })
	return fh
}

func MustRead(t *testing.T, env *testenv.Env, fh uint64, off int64, n int) []byte {
	t.Helper()
	buf := make([]byte, n)
	got, err := env.FS.Files.Read(context.Background(), fh, off, buf)
	if err != nil {
		t.Fatalf("read %d at %d: %v", n, off, err)
	}
	return buf[:got]
}

type Recorder struct {
	Mu      sync.Mutex
	Entries []string
	Inodes  []string
}

func (r *Recorder) Entry(parent uint64, name string) {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	r.Entries = append(r.Entries, fmt.Sprintf("%d/%s", parent, name))
}

func (r *Recorder) Attrs(ino uint64) { r.inode(ino, false) }

func (r *Recorder) Content(ino uint64) { r.inode(ino, true) }

func (r *Recorder) inode(ino uint64, content bool) {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	r.Inodes = append(r.Inodes, FmtInode(ino, content))
}

func Poll(t *testing.T, env *testenv.Env) {
	t.Helper()
	if err := env.FS.PollChanges(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func ReadAll(t *testing.T, env *testenv.Env, path string) []byte {
	t.Helper()
	a := env.MustResolve(path)
	fh := OpenFile(t, env, path)
	return MustRead(t, env, fh, 0, int(a.Size))
}

func Rename(t *testing.T, env *testenv.Env, oldDir, oldName, newDir, newName string) {
	t.Helper()
	err := env.FS.Names.Rename(env.MustResolve(oldDir).Ino, oldName, env.MustResolve(newDir).Ino, newName, 0)
	if err != nil {
		t.Fatalf("rename %s/%s to %s/%s: %v", oldDir, oldName, newDir, newName, err)
	}
}

func Uploads(env *testenv.Env) (content, metadata int) {
	for _, r := range env.Emu.Requests() {
		switch {
		case strings.HasPrefix(r.Path, "/upload/"):
			content++
		case r.Method == http.MethodPatch || (r.Method == http.MethodPost && r.Path == "/drive/v3/files"):
			metadata++
		}
	}
	return content, metadata
}

func Heard(rec *Recorder, parent uint64, names ...string) bool {
	rec.Mu.Lock()
	defer rec.Mu.Unlock()
	for _, name := range names {
		if !slices.Contains(rec.Entries, fmt.Sprintf("%d/%s", parent, name)) {
			return false
		}
	}
	return true
}

func ToldOf(rec *Recorder, ino uint64) bool {
	rec.Mu.Lock()
	defer rec.Mu.Unlock()
	return slices.Contains(rec.Inodes, FmtInode(ino, false))
}

func OpenWriter(t *testing.T, env *testenv.Env, path string, flags uint32) uint64 {
	t.Helper()
	fh, err := env.FS.Files.Open(context.Background(), env.MustResolve(path).Ino, syscall.O_RDWR|flags)
	if err != nil {
		t.Fatalf("open %s for writing: %v", path, err)
	}
	return fh
}

func Rounds(env *testenv.Env, n int) {
	for range n {
		env.Clock.Advance(20 * time.Minute)
		env.FS.SyncOnce(context.Background())
	}
}
