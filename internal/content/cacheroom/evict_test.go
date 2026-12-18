package cacheroom

import (
	"errors"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type pieceRecords struct {
	pieces []stored.CachedPiece
	asked  int
}

func (r *pieceRecords) DirtyIDs() ([]string, error) { return nil, nil }

func (r *pieceRecords) CachedPieces() ([]stored.CachedPiece, error) {
	r.asked++
	return r.pieces, nil
}

type pieceEvictor struct {
	strays  int64
	broken  stored.Ino
	evicted []stored.Ino
}

func (e *pieceEvictor) Held() int64 { return 0 }

func (e *pieceEvictor) EvictStrays(need int64) (int64, error) { return min(need, e.strays), nil }

func (e *pieceEvictor) EvictPiece(p stored.CachedPiece, _ float64) (int64, error) {
	if p.Ino == e.broken {
		return 0, errors.New("the record of the piece is broken")
	}
	e.evicted = append(e.evicted, p.Ino)
	return p.Len, nil
}

func roomOf(recs Records) *Room {
	return &Room{opt: Options{Unit: 4096, Records: recs}, worths: newWorths()}
}

func TestStraysThatFreeEnoughLeaveThePiecesUnread(t *testing.T) {
	t.Parallel()
	recs := &pieceRecords{pieces: []stored.CachedPiece{{Ino: 1, Len: 4096}}}
	ev := &pieceEvictor{strays: 8192}
	if err := roomOf(recs).evict(ev, 8192); err != nil {
		t.Fatal(err)
	}
	if recs.asked != 0 || len(ev.evicted) != 0 {
		t.Fatalf("the pieces were asked for %d times and %v evicted", recs.asked, ev.evicted)
	}
}

func TestAPieceThatFailsKeepsNoOtherFromGoing(t *testing.T) {
	t.Parallel()
	recs := &pieceRecords{pieces: []stored.CachedPiece{{Ino: 1, Len: 4096}, {Ino: 2, Len: 4096},
		{Ino: 3, Len: 4096}}}
	ev := &pieceEvictor{broken: 1}
	err := roomOf(recs).evict(ev, 8192)
	if err == nil {
		t.Fatal("the pass tells nothing of the piece that failed")
	}
	if len(ev.evicted) != 2 || ev.evicted[0] != 2 || ev.evicted[1] != 3 {
		t.Fatalf("after the piece that failed the pass evicted %v, want 2 and 3", ev.evicted)
	}
}
