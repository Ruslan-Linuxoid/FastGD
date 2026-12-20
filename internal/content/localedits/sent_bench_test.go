package localedits

import (
	"crypto/rand"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func BenchmarkNoteSent(b *testing.B) {
	for _, n := range []int{1_000, 10_000, 100_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			e := &edits{opt: Options{Clock: clock.NewFake(time.Unix(0, 0))}, sent: make(map[stored.Ino]sent, n)}
			now := time.Now()
			for i := range n {
				e.sent[stored.Ino(i+1)] = sent{at: now, size: 1, md5: "md5"}
			}
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				e.noteSent(stored.Ino(i%n+1), 1, "md5", 1)
				i++
			}
		})
	}
}

func BenchmarkKeepSentHash(b *testing.B) {
	const size = 64 << 20
	path := filepath.Join(b.TempDir(), "f")
	content := make([]byte, size)
	_, _ = rand.Read(content)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		b.Fatal(err)
	}
	b.SetBytes(size)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := hashOf(path, size); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRecount(b *testing.B) {
	for _, n := range []int{1_000, 10_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			m, store := benchKeeper(b)
			items := make([]stored.Item, n)
			for i := range items {
				items[i] = stored.Item{ID: fmt.Sprintf("1f%d", i), Kind: drivekinds.KindFile,
					Name: fmt.Sprintf("f%d.bin", i), Parent: "root", Size: 10, MD5: "m", Rev: "r1", Version: 1}
			}
			if err := store.PutItems(items); err != nil {
				b.Fatal(err)
			}
			for _, it := range items {
				got, err := store.ByID(it.ID)
				if err != nil {
					b.Fatal(err)
				}
				m.Keeper.State(got)
			}
			b.ReportAllocs()
			for b.Loop() {
				m.Keeper.Recount()
			}
		})
	}
}

func benchKeeper(b *testing.B) (*Files, *database.Store) {
	b.Helper()
	dir := b.TempDir()
	store, err := database.Open(filepath.Join(dir, "meta.db"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { store.Close() })
	if err := store.SetState(statekeys.RootID, "root"); err != nil {
		b.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	q := actionqueue.New()
	clean, err := contentcache.New(contentcache.Options{Dir: filepath.Join(dir, "content"), Records: store.Content(),
		Size: 1 << 30, Log: log, Queue: q, Clock: clock.NewFake(time.Unix(0, 0))})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(clean.Close)
	local := localcontent.New(clean.Slots())
	d := noDrive{}
	return Open(Options{Disk: clean, Local: local, Store: store.Local(), Marks: store.Local(), Drive: d,
		Source: sources{nil, d.StreamRevision}, Clock: clock.NewFake(time.Unix(0, 0)), Log: log, Queue: q,
		RetryAfter: time.Hour}, nil), store
}
