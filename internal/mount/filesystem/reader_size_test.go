//go:build testhooks

package filesystem_test

import (
	"bytes"
	"context"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestAWriterThatReadInTheWindowOfAPollKeepsTheSizeOfItsVersion(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		env := testenv.New(t)
		window := fstest.InPollWindow(env)
		id := env.Emu.WriteFile(env.Emu.Root(), "f.bin", testenv.RandomBytes(64<<10, 1931))
		env.Start()
		fh := fstest.OpenWriter(t, env, "f.bin", 0)
		defer env.FS.Files.Release(fh)
		next := testenv.RandomBytes(128<<10, 1932)
		env.Emu.Update(id, func(f *driveemulator.File) { f.Content = next })
		got := make([]byte, len(next))
		var err error
		wait := window(func() { _, err = env.FS.Files.Read(context.Background(), fh, 0, got) })
		fstest.Poll(t, env)
		wait()
		if err != nil || !bytes.Equal(got, next) {
			t.Fatalf("scenario not built: the read in the window got %v", err)
		}
		env.Emu.Delete(id)
		fstest.Poll(t, env)
		n, err := env.FS.Files.Read(context.Background(), fh, 0, got)
		if err != nil || n != len(next) || !bytes.Equal(got, next) {
			t.Fatalf("once the file is gone from Drive the handle read %d bytes, %v; want the %d of its version",
				n, err, len(next))
		}
	})
}

func TestAnOpenAcrossAPollKeepsTheSizeOfItsVersion(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id := env.Emu.WriteFile(env.Emu.Root(), "f.bin", testenv.RandomBytes(64<<10, 1933))
	at := fstest.AtStep(env, filesystem.OpenStep)
	env.Start()
	next := testenv.RandomBytes(128<<10, 1934)
	var once sync.Once
	at(func() {
		once.Do(func() {
			env.Emu.Update(id, func(f *driveemulator.File) { f.Content = next })
			fstest.Poll(t, env)
		})
	})
	fh := fstest.OpenFile(t, env, "f.bin")
	defer env.FS.Files.Release(fh)
	if got := fstest.MustRead(t, env, fh, 0, len(next)); !bytes.Equal(got, next) {
		t.Fatal("scenario not built: the file opened across the poll reads other bytes than the new version")
	}
	env.Emu.Delete(id)
	fstest.Poll(t, env)
	got := make([]byte, len(next))
	n, err := env.FS.Files.Read(context.Background(), fh, 0, got)
	if err != nil || n != len(next) || !bytes.Equal(got, next) {
		t.Fatalf("once the file is gone from Drive the handle read %d bytes, %v; want the %d of its version",
			n, err, len(next))
	}
}

func TestAWriterFollowingAcrossAPollKeepsTheSizeOfItsVersion(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id := env.Emu.WriteFile(env.Emu.Root(), "f.bin", testenv.RandomBytes(64<<10, 1935))
	at := fstest.AtStep(env, filesystem.OpenStep)
	env.Start()
	fh := fstest.OpenWriter(t, env, "f.bin", 0)
	defer env.FS.Files.Release(fh)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = testenv.RandomBytes(96<<10, 1936) })
	fstest.Poll(t, env)
	last := testenv.RandomBytes(128<<10, 1937)
	var once sync.Once
	at(func() {
		once.Do(func() {
			env.Emu.Update(id, func(f *driveemulator.File) { f.Content = last })
			fstest.Poll(t, env)
		})
	})
	got := make([]byte, len(last))

	for range 2 {
		if _, err := env.FS.Files.Read(context.Background(), fh, 0, got); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(got, last) {
		t.Fatal("scenario not built: the handle does not read the last version")
	}
	env.Emu.Delete(id)
	fstest.Poll(t, env)
	n, err := env.FS.Files.Read(context.Background(), fh, 0, got)
	if err != nil || n != len(last) || !bytes.Equal(got, last) {
		t.Fatalf("once the file is gone from Drive the handle read %d bytes, %v; want the %d of its version",
			n, err, len(last))
	}
}
