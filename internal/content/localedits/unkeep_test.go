package localedits

import (
	"context"
	"errors"
	"net/http"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
	"google.golang.org/api/googleapi"
)

type refusingMarks struct {
	noDrive

	err error
}

func (d refusingMarks) KeepRevision(context.Context, string, string, bool) error { return d.err }

func TestAMarkDriveCouldNotTakeOffStaysNoted(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		err   error
		stays bool
	}{
		{"sign-in", driveerrors.ErrLoginExpired, true},
		{"busy", &googleapi.Error{Code: http.StatusServiceUnavailable}, true},
		{"refused", &googleapi.Error{Code: http.StatusBadRequest}, false},
	} {
		k := openOver(t, t.TempDir(), refusingMarks{noDrive{t}, c.err}, nil, nil)
		if err := k.store.Local().KeepRevision("f", "r1"); err != nil {
			t.Fatal(err)
		}
		err := k.Bases.unkeep(t.Context(), stored.Item{ID: "f", Name: "f"})
		rev, rerr := k.store.Local().KeptRevision("f")
		if rerr != nil || (rev != "") != c.stays || (err != nil) != c.stays {
			t.Errorf("%s: the mark is noted %q after %v, %v", c.name, rev, err, rerr)
		}
	}
}

func TestAWantOfABaseWhileItsFetchRunsOutlivesTheFetch(t *testing.T) {
	t.Parallel()
	k := open(t)
	const ino = stored.Ino(7)
	k.Bases.wantBase(ino)
	if !slices.Contains(k.Bases.DueBases(), ino) {
		t.Fatal("a wanted base is not due")
	}
	k.Bases.wantBase(ino)
	k.Bases.baseTried(t.Context(), ino, nil)
	if !slices.Contains(k.Bases.DueBases(), ino) {
		t.Fatal("a want while the fetch ran is lost with the fetch")
	}
	k.Bases.baseTried(t.Context(), ino, nil)
	if slices.Contains(k.Bases.DueBases(), ino) {
		t.Fatal("a base fetched with no want left is due again")
	}
}

func TestTheSwapsCutShortFinishAlongTheirChain(t *testing.T) {
	t.Parallel()
	got, err := swapOrder(map[string]string{"t": "x", "y": "t", "b": "a"})
	if err != nil || !slices.Equal(got, []string{"b", "y", "t"}) {
		t.Fatalf("the order of the swaps is %q, %v", got, err)
	}
	if _, err := swapOrder(map[string]string{"a": "b", "b": "a"}); !errors.Is(err, errSwapLoop) {
		t.Fatalf("a ring of swaps gives %v", err)
	}
}

type countingMarks struct {
	noDrive

	took *atomic.Int32
}

func (d countingMarks) KeepRevision(context.Context, string, string, bool) error {
	d.took.Add(1)
	return nil
}

func TestTheRemovalOfAMarkWaitsForThePurgeOfItsFile(t *testing.T) {
	t.Parallel()
	took := &atomic.Int32{}
	k := openOver(t, t.TempDir(), countingMarks{noDrive{t}, took}, nil, nil)
	if err := k.store.Local().KeepRevision("f", "r1"); err != nil {
		t.Fatal(err)
	}
	held, err := k.q.Acquire(t.Context(), false, actionqueue.Purge, actionqueue.Subtree("f"))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- k.Bases.unkeep(t.Context(), stored.Item{ID: "f", Name: "f"}) }()
	for k.q.Waiting() == 0 {
		runtime.Gosched()
	}
	if took.Load() != 0 {
		t.Fatal("the mark went off while the purge of the file ran")
	}
	held.Done()
	if err := <-done; err != nil || took.Load() != 1 {
		t.Fatalf("after the purge the removal gives %v, Drive took %d changes", err, took.Load())
	}
}
