//go:build testhooks

package workcopy_test

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestAFirstWriteUnderCachePressureFetchesItsBaseOnce(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.CacheSize = 8 * fstest.Mib
	const size = 12 * fstest.Mib
	env.Emu.WriteFile(env.Emu.Root(), "edit.bin", testenv.RandomBytes(size, 31))
	env.Emu.WriteFile(env.Emu.Root(), "other.bin", testenv.RandomBytes(size, 32))
	env.Start()
	edited := fstest.Item(t, env, "edit.bin")
	other := fstest.OpenFile(t, env, "other.bin")
	env.Emu.ResetRequests()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for off := int64(0); off < size; off += 256 * fstest.Kib {
			fstest.MustRead(t, env, other, off, 256*fstest.Kib)
		}
	}()
	if err := env.FS.Files.Truncate(context.Background(), uint64(edited.Ino), size-1); err != nil {
		t.Fatal(err)
	}
	<-done
	if got := fetchedOf(env, edited.ID); got > size+fstest.Mib {
		t.Fatalf("the first write fetched %d bytes of a file of %d", got, int64(size))
	}
}

func fetchedOf(env *testenv.Env, id string) int64 {
	var n int64
	for _, r := range env.Emu.Requests() {
		if r.Query.Get("alt") != "media" || !strings.Contains(r.Path, id) {
			continue
		}
		from, to, ok := strings.Cut(strings.TrimPrefix(r.Range, "bytes="), "-")
		a, aerr := strconv.ParseInt(from, 10, 64)
		b, berr := strconv.ParseInt(to, 10, 64)
		if !ok || aerr != nil || berr != nil {
			continue
		}
		n += b - a + 1
	}
	return n
}
