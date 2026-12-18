package lostfound_test

import (
	"maps"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

func TestTheJournalHoldsAChangeOfFileIDTillFinished(t *testing.T) {
	t.Parallel()
	s := store(t)
	put := func(tx database.Tx) error { return lostfound.Journal(tx, "new", "old") }
	if err := s.InTx("give a fileId", put); err != nil {
		t.Fatal(err)
	}
	if got, err := lostfound.Unfinished(s); err != nil || !maps.Equal(got, map[string]string{"new": "old"}) {
		t.Fatalf("the journal holds %v, %v; want new by old", got, err)
	}
	if err := lostfound.Finished(s, "new"); err != nil {
		t.Fatal(err)
	}
	if got, err := lostfound.Unfinished(s); err != nil || len(got) != 0 {
		t.Fatalf("the journal holds %v, %v after Finished; want nothing", got, err)
	}
}
