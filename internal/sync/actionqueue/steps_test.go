package actionqueue

import (
	"testing"
	"testing/synctest"
)

func TestAnOuterActionGoesAtTheEndOfAStepOfAnInnerOne(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		q := New()
		evict := mustGo(t, q, false, Evict, File(7))
		read := later(t, q, true, Read, File(7))
		yielded := make(chan error, 1)
		go func() { yielded <- evict.Yield(t.Context()) }()
		r := got(t, read)
		select {
		case err := <-yielded:
			t.Fatalf("the inner action went on beside the outer one: %v", err)
		default:
		}
		r.Done()
		if err := soon(t, yielded); err != nil {
			t.Fatal(err)
		}
		evict.Done()
		idleSoon(t, q)
	})
}
