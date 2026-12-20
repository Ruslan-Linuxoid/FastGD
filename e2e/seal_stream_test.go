//go:build e2e

package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

func TestASealedDownloadTurnsAStream(t *testing.T) {
	e := startEmu(t)
	vault := e.Mkdir(e.Root(), "Vault")
	e.WriteFile(vault, "a.txt", []byte("sealed a"))
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	place := copyPlace(t, d, nil)
	d.mustMount("add", "My Drive/Vault", place)
	d.mustMount("seal", place)
	waitSealed(t, e, key, []byte("sealed a"), "Vault", "a.txt")
	d.mustMount("mode", place, "download")
	requireCopyAt(t, place, "sealed a")
	d.mustMount("mode", place, "stream")

	waitFor(t, "the change of mode taken to its end", func() bool {
		return len(begunSwitches(t, d)) == 0 && bound(place) &&
			strings.Contains(d.mustMount("list"), "\tstream, sealed\tbound")
	})
	requireContent(t, place+"/a.txt", "sealed a")
	if rowAt(t, d, place).Over {
		t.Error("the stream is bound over files of the download left at the place")
	}
}

func rowAt(t *testing.T, d *daemon, place string) folderlist.Row {
	t.Helper()
	var data []byte
	var err error
	asService(t, "the list is in the cache of the service", func() {
		data, err = os.ReadFile(filepath.Join(d.cache, "mounts.json"))
	})
	if err != nil {
		t.Fatal(err)
	}
	var rows []folderlist.Row
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Target == place {
			return r
		}
	}
	t.Fatalf("the list holds no row at %s", place)
	return folderlist.Row{}
}
