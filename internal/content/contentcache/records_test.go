package contentcache

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type memRecords struct {
	mu     sync.Mutex
	files  map[string]stored.Item
	pieces map[stored.Ino][]stored.Piece
}

func newMemRecords(files ...stored.Item) *memRecords {
	m := &memRecords{files: map[string]stored.Item{}, pieces: map[stored.Ino][]stored.Piece{}}
	for _, it := range files {
		m.files[it.ID] = it
	}
	return m
}

func (m *memRecords) Knows(id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.files[id]
	return ok, nil
}

func (m *memRecords) ByID(id string) (stored.Item, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	it, ok := m.files[id]
	if !ok {
		return stored.Item{}, database.ErrNotFound
	}
	return it, nil
}

func (m *memRecords) DirtyIDs() ([]string, error) {
	items, err := m.Dirty()
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	return ids, err
}

func (m *memRecords) Dirty() ([]stored.Item, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []stored.Item
	for _, it := range m.files {
		if it.Dirty {
			out = append(out, it)
		}
	}
	return out, nil
}

func (m *memRecords) Pieces(ino stored.Ino) ([]stored.Piece, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.pieces[ino]), nil
}

func (m *memRecords) AddPiece(ino stored.Ino, off, n int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if slices.ContainsFunc(m.pieces[ino], func(p stored.Piece) bool { return p.Off == off }) {
		return fmt.Errorf("a piece of %d at %d is recorded already", ino, off)
	}
	ps := slices.Concat(m.pieces[ino], []stored.Piece{{Off: off, Len: n}})
	slices.SortFunc(ps, func(a, b stored.Piece) int { return int(a.Off - b.Off) })
	m.pieces[ino] = ps
	return nil
}

func (m *memRecords) ReplacePieces(ino stored.Ino, pieces []stored.Piece) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ps := slices.Clone(pieces)
	slices.SortFunc(ps, func(a, b stored.Piece) int { return int(a.Off - b.Off) })
	m.pieces[ino] = ps
	return nil
}

func (m *memRecords) DeletePiece(ino stored.Ino, off int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pieces[ino] = slices.DeleteFunc(m.pieces[ino], func(p stored.Piece) bool { return p.Off == off })
	return nil
}

func (m *memRecords) DeletePieces(ino stored.Ino) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.pieces, ino)
	return nil
}

func (m *memRecords) CachedPieces() ([]stored.CachedPiece, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []stored.CachedPiece
	for _, it := range m.files {
		if it.Dirty {
			continue
		}
		for _, p := range m.pieces[it.Ino] {
			out = append(out, stored.CachedPiece{Ino: it.Ino, ID: it.ID, Off: p.Off, Len: p.Len})
		}
	}
	return out, nil
}

func TestRoomAtAStartComesFromTheRecords(t *testing.T) {
	rec := newMemRecords(
		stored.Item{Ino: 2, ID: "1clean", Kind: drivekinds.KindFile, RExists: true},
		stored.Item{Ino: 3, ID: "1other", Kind: drivekinds.KindFile, RExists: true},
		stored.Item{Ino: 4, ID: "1edited", Kind: drivekinds.KindFile, RExists: true, Dirty: true, Size: 700},
	)
	for _, p := range []struct {
		ino    stored.Ino
		off, n int64
	}{{2, 0, 100}, {2, 8192, 4097}, {3, 0, 4096}, {4, 0, 50000}} {
		if err := rec.AddPiece(p.ino, p.off, p.n); err != nil {
			t.Fatal(err)
		}
	}
	c, err := New(Options{Queue: actionqueue.New(),
		Dir: filepath.Join(t.TempDir(), "content"), Records: rec, Size: 1 << 30,
		Log: slog.New(slog.DiscardHandler), Clock: clock.NewFake(time.Unix(0, 0)),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	if got, want := c.Room().Used(), int64(6*4096); got != want {
		t.Fatalf("the cache takes %d bytes at its start, want %d", got, want)
	}
}

func TestHeldCountsCleanPiecesAndLocalFiles(t *testing.T) {
	rec := newMemRecords(
		stored.Item{Ino: 2, ID: "1clean", Kind: drivekinds.KindFile, RExists: true},
		stored.Item{Ino: 4, ID: "1edited", Kind: drivekinds.KindFile, RExists: true, Dirty: true, Size: 700},
		stored.Item{Ino: 5, ID: "1trashed", Kind: drivekinds.KindFile, RExists: true, Dirty: true, Trashed: true, Size: 30},
		stored.Item{Ino: 6, ID: "1lost", Kind: drivekinds.KindFile, Dirty: true, Lost: true, Size: 5},
		stored.Item{Ino: 7, ID: "1lostgone", Kind: drivekinds.KindFile, Dirty: true, Lost: true, Trashed: true,
			Size: 1000000},
		stored.Item{Ino: 8, ID: "1lock", Kind: drivekinds.KindFile, Dirty: true, Service: true, Size: 2},
	)
	for _, p := range []struct {
		ino    stored.Ino
		off, n int64
	}{{2, 0, 100}, {2, 8192, 4097}, {4, 0, 50000}} {
		if err := rec.AddPiece(p.ino, p.off, p.n); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Held(rec)
	if want := int64(100 + 4097 + 700 + 30 + 5 + 2); err != nil || got != want {
		t.Fatalf("the cache holds %d bytes, want %d: %v", got, want, err)
	}
}
