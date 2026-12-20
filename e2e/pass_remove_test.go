//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func filesAt(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	return len(entries)
}

func TestARemoveStopsAPassAtTheEndOfItsStep(t *testing.T) {
	const files = 20
	e := startEmu(t)
	docs := e.Mkdir(e.Mkdir(e.Root(), "Work"), "Docs")
	for i := range files {
		e.WriteFile(docs, fmt.Sprintf("f%02d.txt", i), []byte("f"))
	}
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, nil)

	const perFile = time.Second
	e.SetMediaDelay(perFile)
	startCopy(t, d, "My Drive/Work/Docs", place)
	waitFor(t, "the first file of the copy", func() bool { return filesAt(place) > 0 })
	began := time.Now()
	d.mustMount("remove", place)
	if took := time.Since(began); took > 10*time.Second {
		t.Fatalf("the remove waited %s for the pass", took)
	}
	left := filesAt(place)

	fast.Sleep(onFast(5 * perFile))
	if n := filesAt(place); n != left || n >= files {
		t.Fatalf("the place holds %d files after the remove, %d at it, of %d", n, left, files)
	}
	asService(t, "the state of a copy is in the cache of the service, which the owner does not list", func() {
		if kept, err := filepath.Glob(filepath.Join(d.cache, "copies", "*")); err != nil || len(kept) != 0 {
			t.Fatalf("the copy keeps %v after its remove, %v", kept, err)
		}
	})
	if out := d.mustMount("list"); strings.Contains(out, place) {
		t.Fatalf("mount list shows %q after the remove", out)
	}
}
