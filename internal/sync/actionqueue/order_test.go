package actionqueue

import (
	"slices"
	"testing"
	"testing/synctest"
)

func TestAnActionDoesNotOvertakeAWaitingOneInItsWay(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		fetch := mustGo(t, q, false, Download, pieceOf(7, 1))
		evict := later(t, q, false, Evict, File(7))
		mustWait(t, q, true, Read, pieceOf(7, 2))
		reads := make([]<-chan *Ticket, 0, 3)
		for range cap(reads) {
			reads = append(reads, later(t, q, true, Read, pieceOf(7, 2)))
		}
		fetch.Done()
		e := got(t, evict)
		still(t, reads[0])
		e.Done()
		for _, r := range reads {
			got(t, r).Done()
		}
	})
}

func TestARemovalAndAnAddingOfOnePlaceKeepTheirOrder(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		tick := mustGo(t, q, false, Tick, Place("/home/u/other"))
		remove := later(t, q, true, MountChange, Place("/home/u/docs"), Place("/home/u/other"))
		add := later(t, q, true, MountChange, Place("/home/u/docs"))
		still(t, add)
		tick.Done()
		r := got(t, remove)
		still(t, add)
		r.Done()
		got(t, add).Done()
	})
}

func TestOuterAndLightActionsRankFirst(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		ts := []*Ticket{
			q.ticket(Upload, false, nil), q.ticket(Evict, false, nil),
			q.ticket(MountChange, true, nil), q.ticket(Write, true, nil), q.ticket(Check, true, nil),
		}
		slices.SortStableFunc(ts, func(a, b *Ticket) int { return b.rank() - a.rank() })
		order := make([]Kind, 0, len(ts))
		for _, tk := range ts {
			order = append(order, tk.kind)
		}
		if want := []Kind{Write, Check, MountChange, Evict, Upload}; !slices.Equal(order, want) {
			t.Fatalf("the order is %v, want %v", order, want)
		}
	})
}

func TestAnOuterActionTakesAResourceFirst(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		pass := mustGo(t, q, false, CopyPass, Place("/home/u/x"))
		tick := later(t, q, false, Tick, Place("/home/u/a"))
		add := later(t, q, true, MountChange, Place("/home/u/b"))
		pass.Done()
		got(t, add).Done()
		got(t, tick).Done()
	})
}

func TestAnOuterActionLiftsTheInnerOnesItWaitsFor(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		pass := mustGo(t, q, false, CopyPass, Place("/home/u/x"))
		tick := later(t, q, false, Tick, Place("/home/u/a"))
		other := later(t, q, false, CopyPass, Place("/home/u/b"))
		add := later(t, q, true, MountChange, Place("/home/u/b"))
		pass.Done()
		o := got(t, other)
		still(t, tick)
		o.Done()
		got(t, add).Done()
		got(t, tick).Done()

		evict := mustGo(t, q, false, Evict, File(7))
		read := later(t, q, true, Read, File(7))
		q.mu.Lock()
		lifted := evict.lifted
		q.mu.Unlock()
		if !lifted {
			t.Fatal("the running eviction an outer read waits for is not lifted")
		}
		child, err := evict.Child(t.Context(), Check, File(8))
		if err != nil {
			t.Fatal(err)
		}
		if !child.outer {
			t.Fatal("a child of a lifted action does not go as outer")
		}
		child.Done()
		evict.Done()
		got(t, read).Done()
	})
}
