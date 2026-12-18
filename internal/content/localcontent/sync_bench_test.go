package localcontent_test

import (
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
)

func diskCache(b *testing.B) *cache {
	b.Helper()
	dir := b.TempDir()
	if under := filepath.Join("..", "..", "..", ".cache"); dirExists(under) {

		d, err := os.MkdirTemp(under, "bench-sync-")
		if err != nil {
			b.Fatal(err)
		}
		b.Cleanup(func() { _ = os.RemoveAll(d) })
		dir = d
	}
	return &cache{dir: dir, marked: map[string]bool{}}
}

func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

func BenchmarkSyncsOfOneFileAtOnce(b *testing.B) {
	c := diskCache(b)
	l := localcontent.New(c)
	if err := l.PutLocal("f", make([]byte, 1<<20)); err != nil {
		b.Fatal(err)
	}
	fd, err := l.OpenWrite("f")
	if err != nil {
		b.Fatal(err)
	}
	defer fd.Close()
	var at atomic.Int64
	page := make([]byte, 4096)
	b.SetParallelism(4)
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			off := at.Add(1) % 256 * int64(len(page))
			if _, err := diskio.WriteAt(fd, page, off, diskio.Program); err != nil {
				b.Error(err)
				return
			}
			if err := l.SyncLocal("f", diskio.Program); err != nil {
				b.Error(err)
				return
			}
		}
	})
}

func BenchmarkPutLocal(b *testing.B) {
	l := localcontent.New(diskCache(b))
	content := make([]byte, 64<<10)
	b.ResetTimer()
	for i := range b.N {
		if err := l.PutLocal("f"+strconv.Itoa(i%64), content); err != nil {
			b.Fatal(err)
		}
	}
}
