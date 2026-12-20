package roothelper

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

type denyAll struct{}

func (denyAll) Allows(target string, _ ...folderlist.Mode) error {
	return fmt.Errorf("%s is not approved", target)
}

func TestTheHelperUnbindsOnlyItsOwnBinds(t *testing.T) {
	t.Parallel()
	th := newTestHelper(t)
	other := filepath.Join(th.outside, "other")
	own := filepath.Join(th.mountPoint, "own")
	if err := os.Mkdir(own, 0o755); err != nil {
		t.Fatal(err)
	}
	th.ours[other], th.ours[own] = true, true
	th.places = denyAll{}
	if err := th.unbind(other); err == nil || len(th.unmounted) != 0 {
		t.Fatalf("a bind of another mount at a place not approved was unbound: %v", err)
	}
	if err := th.unbind(own); err != nil || len(th.unmounted) != 1 {
		t.Fatalf("a bind of the own mount at a place not approved: %v, unmounted %q", err, th.unmounted)
	}
	th.places = allowAll{}
	if err := th.unbind(other); err != nil || len(th.unmounted) != 2 {
		t.Fatalf("a bind at a place approved for a stream: %v, unmounted %q", err, th.unmounted)
	}
}

func TestALinkAboveThePlaceLeadsNoUnbind(t *testing.T) {
	t.Parallel()
	th := newTestHelper(t)
	th.places = allowAll{}
	docs, foreign := filepath.Join(th.outside, "Docs"), t.TempDir()
	if err := os.Mkdir(filepath.Join(foreign, "place"), 0o755); err != nil {
		t.Fatal(err)
	}
	th.ours[filepath.Join(foreign, "place")] = true
	if err := os.Symlink(foreign, docs); err != nil {
		t.Fatal(err)
	}
	if err := th.unbind(filepath.Join(docs, "place")); err == nil || len(th.unmounted) != 0 {
		t.Fatalf("an unbind through a link above the place: %v, unmounted %q", err, th.unmounted)
	}
}
