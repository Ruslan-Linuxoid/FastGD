//go:build testhooks

package encryption_test

import (
	"bytes"
	"context"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestASealShorterThanItsRowFailsTheRead(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	content := testenv.RandomBytes(256<<10, 383)
	fstest.SealedInDrive(t, env, content)
	env.Start()
	id := fstest.Item(t, env, "f.bin").ID
	if err := env.FS.Close(); err != nil {
		t.Fatal(err)
	}
	env.FS = nil
	db := filepath.Join(env.Dir, "meta.db")
	if err := fstest.ExecSQL(db, `UPDATE items SET seal_size = seal_size + 100 WHERE id = '`+id+`'`); err != nil {
		t.Fatal(err)
	}
	env.Start()
	fh, err := env.FS.Files.Open(context.Background(), env.MustResolve("f.bin").Ino, syscall.O_RDONLY)
	if err != nil {
		t.Fatal(err)
	}
	_, err = env.FS.Files.Read(context.Background(), fh, 0, make([]byte, 4096))
	env.FS.Files.Release(fh)
	testenv.RequireErrno(t, err, syscall.EIO)
	if err := env.FS.Close(); err != nil {
		t.Fatal(err)
	}
	env.FS = nil
	if err := fstest.ExecSQL(db, `UPDATE items SET seal_size = seal_size - 100 WHERE id = '`+id+`'`); err != nil {
		t.Fatal(err)
	}
	env.Start()
	if got := fstest.ReadAll(t, env, "f.bin"); !bytes.Equal(got, content) {
		t.Fatal("the seal of its own size reads other content")
	}
}
