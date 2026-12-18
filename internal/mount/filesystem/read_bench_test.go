//go:build testhooks

package filesystem_test

import (
	"context"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func BenchmarkReadOfACachedFile(b *testing.B) {
	env := testenv.New(b)
	env.Emu.WriteFile(env.Emu.Root(), "f.bin", testenv.RandomBytes(fstest.Mib, 41))
	env.Start()
	fh, err := env.FS.Files.Open(context.Background(), env.MustResolve("f.bin").Ino, syscall.O_RDONLY)
	if err != nil {
		b.Fatal(err)
	}
	defer env.FS.Files.Release(fh)
	buf := make([]byte, 64*fstest.Kib)
	for off := int64(0); off < fstest.Mib; off += 64 * fstest.Kib {
		if _, err := env.FS.Files.Read(context.Background(), fh, off, buf); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	off := int64(0)
	for b.Loop() {
		if _, err := env.FS.Files.Read(context.Background(), fh, off, buf); err != nil {
			b.Fatal(err)
		}
		off = (off + 64*fstest.Kib) % fstest.Mib
	}
}
