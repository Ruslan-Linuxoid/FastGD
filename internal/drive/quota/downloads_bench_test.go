package quota

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func BenchmarkNoteDownloadRefused(b *testing.B) {
	for _, files := range []int{1, 1000} {
		b.Run(fmt.Sprint(files, "files"), func(b *testing.B) {
			store, err := database.Open(filepath.Join(b.TempDir(), "meta.db"))
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() { _ = store.Close() })
			c := clock.NewFake(time.Unix(1_700_000_000, 0))
			q := New(store, c, Limits{}, slog.New(slog.DiscardHandler))
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				q.NoteDownload(fmt.Sprint("1f", i%files), driveerrors.ErrDownloadQuota)
				c.Advance(time.Millisecond)
				i++
			}
		})
	}
}
