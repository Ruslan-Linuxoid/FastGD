package cacheroom

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestJoinedPiecesKeepTheirHits(t *testing.T) {
	w := newWorths()
	w.known(7, 0, 2).floor = 1
	w.known(7, 4096, 3).floor = 5
	w.known(7, 8192, 1)
	w.known(7, 1<<20, 4)
	w.known(8, 0, 9)
	w.Joined(7, []stored.Piece{{Off: 0, Len: 12288}, {Off: 1 << 20, Len: 4096}})
	if got := w.of[7]; len(got) != 2 || got[0].hits != 6 || got[0].floor != 5 || got[1<<20].hits != 4 {
		t.Fatalf("after the join the file has %d pieces, the first %+v", len(got), got[0])
	}
	if w.of[8][0].hits != 9 {
		t.Fatal("the join of one file changed the hits of another")
	}
}

func TestAdoptedFileHasTheHitsOfItsEdits(t *testing.T) {
	w := newWorths()
	w.local[7] = 5
	w.known(7, 4096, 3)
	w.Adopted(7, 4096)
	if got := w.of[7]; len(got) != 1 || got[0].hits != 5 || len(w.local) != 0 {
		t.Fatalf("the adopted file has the pieces %v, and %d files counted as changed here", got, len(w.local))
	}
}

func TestTheReadAPieceCameForIsNotCountedTwice(t *testing.T) {
	w := newWorths()
	w.Came(7, 0, 4096, 0)
	w.Hit(7, 0)
	w.Came(7, 4096, 8192, 1)
	if a, b := w.of[7][0].hits, w.of[7][4096].hits; a != 1 || b != 1 {
		t.Fatalf("a piece fetched ahead and read has %d hits, one read as it came %d, want 1 and 1", a, b)
	}
	w.Hit(7, 0)
	w.Hit(7, 4096)
	if a, b := w.of[7][0].hits, w.of[7][4096].hits; a != 2 || b != 2 {
		t.Fatalf("read once more, the pieces have %d and %d hits, want 2 and 2", a, b)
	}
}

func TestReadsFromTheDownloadAreHitsOfThePiece(t *testing.T) {
	w := newWorths()
	w.Came(7, 0, 4096, 3)
	if got := w.of[7][0].hits; got != 3 {
		t.Fatalf("a piece three reads took from its download comes with %d hits, want 3", got)
	}
	w.Hit(7, 0)
	if got := w.of[7][0].hits; got != 4 {
		t.Fatalf("a read of the recorded piece makes %d hits, want 4", got)
	}
}

func TestAJoinOfNoPiecesKeepsNothing(t *testing.T) {
	w := newWorths()
	w.known(7, 0, 2)
	w.Joined(7, nil)
	w.Joined(8, []stored.Piece{{Off: 0, Len: 4096}})
	if len(w.of) != 0 {
		t.Fatalf("joins with no hits left %v", w.of)
	}
}
