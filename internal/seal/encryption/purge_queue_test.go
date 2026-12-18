package encryption

import (
	"context"
	"slices"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type gated struct {
	mu      sync.Mutex
	revs    []string
	at      chan struct{}
	open    chan struct{}
	noting  func()
	deleted []string
}

func (d *gated) Get(context.Context, string) (*driveapi.File, error) {
	return &driveapi.File{HeadRevision: "seal"}, nil
}

func (d *gated) Revisions(context.Context, string) ([]string, error) {
	d.mu.Lock()
	first := d.at != nil
	at := d.at
	d.at = nil
	d.mu.Unlock()
	if first {
		close(at)
		if d.noting != nil {
			d.noting()
		}
		<-d.open
	}
	return slices.Clone(d.revs), nil
}

func (d *gated) DeleteRevision(_ context.Context, _, rev string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.deleted = append(d.deleted, rev)
	return nil
}

func (d *gated) UpdateMeta(context.Context, string, driveapi.MetaUpdate) (*driveapi.File, error) {
	return &driveapi.File{}, nil
}

func newGated(revs []string) *gated {
	return &gated{revs: revs, at: make(chan struct{}), open: make(chan struct{})}
}

func TestANoteDuringAPurgeIsKept(t *testing.T) {
	t.Parallel()
	p := policyOver(t, stored.Item{ID: "f", Parent: "root", Name: "f", Kind: drivekinds.KindFile})
	drive := newGated([]string{"open", "seal"})
	drive.noting = func() {
		p.PurgeLater("f", "seal-2")
		p.PurgeLater("g", "seal")
	}
	close(drive.open)
	p.PurgeLater("f", "seal")
	p.Purge(t.Context(), drive)
	if left := lines(p.store, statekeys.SealPurge); !slices.Equal(left, []string{"f seal-2", "g seal"}) {
		t.Fatalf("after the purge the list holds %q, want the lines noted while it went", left)
	}
}

func TestTwoPurgesAtOnceDeleteOnce(t *testing.T) {
	t.Parallel()
	twoPurgesDeleteOnce(t, stored.Item{ID: "f", Parent: "root", Name: "f", Kind: drivekinds.KindFile})
}

func TestTwoPurgesOfAFileGoneHereDeleteOnce(t *testing.T) {
	t.Parallel()
	twoPurgesDeleteOnce(t)
}

func twoPurgesDeleteOnce(t *testing.T, items ...stored.Item) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		p := policyOver(t, items...)
		drive := newGated([]string{"open-1", "open-2", "seal"})
		at := drive.at
		p.PurgeLater("f", "seal")
		var wg sync.WaitGroup
		wg.Go(func() { p.Purge(t.Context(), drive) })
		<-at
		wg.Go(func() { p.Purge(t.Context(), drive) })

		synctest.Wait()
		close(drive.open)
		wg.Wait()
		if want := []string{"open-1", "open-2"}; !slices.Equal(drive.deleted, want) {
			t.Fatalf("two purges deleted %q, want %q once", drive.deleted, want)
		}
	})
}
