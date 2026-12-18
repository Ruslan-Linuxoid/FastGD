//go:build testhooks

package fstest

import (
	"context"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
)

func ChangedUnfetched(t *testing.T, env *testenv.Env) {
	t.Helper()
	it := Item(t, env, "f.bin")
	if err := env.FS.MarkChangedHere(uint64(it.Ino)); err != nil {
		t.Fatal(err)
	}
	if it = Item(t, env, "f.bin"); !it.Dirty || it.Base != it.Size || Cached(t, env, "f.bin") != 0 {
		t.Fatalf("scenario not built: the file is changed here %v with %d of its %d bytes from Drive", it.Dirty, it.Base,
			it.Size)
	}
}

func FromDrive(t *testing.T, size int, seed uint64) (*testenv.Env, []byte) {
	t.Helper()
	env := testenv.New(t)
	return env, StartWith(env, size, seed)
}

func StartWith(env *testenv.Env, size int, seed uint64) []byte {
	content := testenv.RandomBytes(size, seed)
	env.Emu.WriteFile(env.Emu.Root(), "f.bin", content)
	env.Start()
	env.Emu.ResetRequests()
	return content
}

func ReadClosed(t *testing.T, env *testenv.Env, path string) []byte {
	t.Helper()
	a := env.MustResolve(path)
	fh, err := env.FS.Files.Open(context.Background(), a.Ino, syscall.O_RDONLY)
	if err != nil {
		t.Fatal(err)
	}
	defer env.FS.Files.Release(fh)
	got := MustRead(t, env, fh, 0, int(a.Size))
	testenv.WaitUntil(t, func() bool { return Cached(t, env, path) == a.Size })
	return got
}

func GiveID(t *testing.T, env *testenv.Env, path string) string {
	t.Helper()
	id, err := env.FS.GiveID(env.MustResolve(path).Ino)
	if err != nil || drivekinds.IsLocalKey(id) {
		t.Fatalf("give %s a fileId: %q, %v", path, id, err)
	}
	return id
}

func ContentFile(env *testenv.Env, id string) string {
	return contentcache.PathIn(filesystem.ContentDir(env.Dir), id)
}
