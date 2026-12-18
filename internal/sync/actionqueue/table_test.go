package actionqueue

import (
	"fmt"
	"testing"
	"testing/synctest"
)

var wantPairs = [][2]Kind{
	{Read, Evict}, {Read, FirstWrite}, {Read, Apply}, {Evict, Invalidate}, {Evict, FirstWrite},
	{Check, Evict}, {Check, Invalidate}, {Check, FirstWrite},
	{Download, Evict}, {Download, Invalidate}, {Download, FirstWrite},
	{FirstWrite, Apply},
	{Write, Record}, {Record, Apply}, {Upload, Upload}, {Upload, Conflict}, {Conflict, Conflict}, {Purge, Purge},
	{Apply, Apply}, {Apply, ReadAnew}, {ReadAnew, ReadAnew},
	{SealMark, SealMark}, {SealMark, Reseal}, {SealMark, Name}, {SealMark, Apply},
	{Name, Name}, {Name, ToStream}, {Name, Apply},
	{MountChange, MountChange}, {MountChange, Tick}, {MountChange, CopyPass}, {MountChange, ToStream},
	{MountChange, SealMark},
	{Tick, CopyPass}, {Tick, ToStream},
	{ToStream, Write}, {ToStream, FirstWrite}, {ToStream, Upload},
}

func TestTheTableIsThatOfTheInventory(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		want := map[[2]Kind]bool{}
		for _, p := range wantPairs {
			want[p], want[[2]Kind{p[1], p[0]}] = true, true
		}
		for a := Read; a < kinds; a++ {
			for b := Read; b < kinds; b++ {
				if got := table[a][b] != apart; got != want[[2]Kind{a, b}] {
					t.Errorf("%v and %v get in the way: %v, want %v", a, b, got, want[[2]Kind{a, b}])
				}
			}
		}
	})
}

func TestEachPairOfTheTableGetsInTheWay(t *testing.T) {
	t.Parallel()
	for _, p := range wantPairs {
		for _, ab := range [][2]Kind{p, {p[1], p[0]}} {
			t.Run(fmt.Sprint(ab[0], "-", ab[1]), func(t *testing.T) {
				t.Parallel()
				synctest.Test(t, func(t *testing.T) {
					if !clashes(ab[0], objectsOf(ab[0]), ab[1], objectsOf(ab[1])) {
						t.Fatal("the pair does not get in the way")
					}
					q := New()
					first := mustGo(t, q, false, ab[0], objectsOf(ab[0])...)
					mustWait(t, q, false, ab[1], objectsOf(ab[1])...)
					first.Done()
					mustGo(t, q, false, ab[1], objectsOf(ab[1])...).Done()
				})
			})
		}
	}
}

func TestThePairsThatMustNotWaitGoSideBySide(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		for _, ab := range [][2]Kind{{CopyPass, Read}, {CopyPass, Download}} {
			q := New()
			first := mustGo(t, q, false, ab[0], File(7), Place("/home/u/docs"))
			mustGo(t, q, false, ab[1], File(7), Place("/home/u/docs")).Done()
			first.Done()
		}
	})
}

func TestActionsOnObjectsApartGoSideBySide(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		for _, c := range []struct {
			a, b   Kind
			oa, ob Object
		}{
			{Read, Evict, File(7), File(8)},
			{Read, Evict, pieceOf(7, 1), pieceOf(7, 2)},
			{SealMark, Name, Subtree("f1", "root"), Subtree("f2", "root")},
			{Name, Name, Subtree("f1", "root"), Subtree("f2", "f1", "root")},
			{Apply, Apply, File(7), File(8)},
		} {
			q := New()
			first := mustGo(t, q, false, c.a, c.oa)
			mustGo(t, q, false, c.b, c.ob).Done()
			first.Done()
		}
	})
}

func TestObjectsMeetAsTheyNest(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		for _, c := range []struct {
			a, b         Object
			exact, meets bool
		}{
			{pieceOf(7, 1), File(7), false, true},
			{pieceOf(7, 1), pieceOf(7, 1), false, true},
			{pieceOf(7, 1), pieceOf(7, 2), false, false},
			{Place("/home/u/docs"), Place("/home/u/docs/a"), false, true},
			{Place("/home/u/docs"), Place("/home/u/docs2"), false, false},
			{Place("/home/u/docs/"), Place("/home/u/docs"), true, true},
			{Subtree("f1", "root"), Subtree("f2", "f1", "root"), false, true},
			{Subtree("f1", "root"), Subtree("f2", "f1", "root"), true, false},
			{Subtree("f1", "root"), Subtree("f1", "root"), true, true},
			{DriveToken, DriveToken, false, true},
			{DriveToken, ResealList, false, false},
			{File(7), Subtree("f1", "root"), false, false},
		} {
			if got := overlap(c.a, c.b, c.exact); got != c.meets {
				t.Errorf("%+v and %+v, exact %v: meet %v, want %v", c.a, c.b, c.exact, got, c.meets)
			}
			if got := overlap(c.b, c.a, c.exact); got != c.meets {
				t.Errorf("%+v and %+v, exact %v: meet %v the other way round, want %v", c.b, c.a, c.exact, got, c.meets)
			}
		}
	})
}
