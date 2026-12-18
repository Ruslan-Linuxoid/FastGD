package workcopy

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func BenchmarkWalksOfAFill(b *testing.B) {
	const page = 4096
	for _, n := range []int{1_000, 10_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			fd, err := os.Create(filepath.Join(b.TempDir(), "base"))
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() { _ = fd.Close() })
			size := int64(2 * n * page)
			buf := make([]byte, page)
			b.ReportAllocs()
			for b.Loop() {
				b.StopTimer()
				holed(b, fd, size, buf)
				b.StartTimer()
				w := &working{base: size}
				err := w.eachPiece(fd, "id", func() int64 { return 1 << 20 }, func(p span) error {
					holes, err := w.missing(fd, "id", func(int64) span { return p })
					for _, h := range holes {
						if err == nil {
							_, err = fd.WriteAt(buf[:h.len()], h.off)
						}
					}
					return err
				})
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func holed(b *testing.B, fd *os.File, size int64, buf []byte) {
	b.Helper()
	if err := fd.Truncate(0); err != nil {
		b.Fatal(err)
	}
	if err := fd.Truncate(size); err != nil {
		b.Fatal(err)
	}
	for off := int64(len(buf)); off < size; off += 2 * int64(len(buf)) {
		if _, err := fd.WriteAt(buf, off); err != nil {
			b.Fatal(err)
		}
	}
}
