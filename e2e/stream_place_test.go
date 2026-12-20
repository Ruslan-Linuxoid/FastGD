//go:build e2e

package e2e

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

func editRow(t *testing.T, d *daemon, place string, edit func(r *folderlist.Row)) {
	t.Helper()
	asService(t, "the list is in the cache of the service, which a user of its own may change", func() {
		editRowAsService(t, d, place, edit)
	})
}

func editRowAsService(t *testing.T, d *daemon, place string, edit func(r *folderlist.Row)) {
	t.Helper()
	path := filepath.Join(d.cache, "mounts.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows []folderlist.Row
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	for i := range rows {
		if rows[i].Target == place {
			edit(&rows[i])
		}
	}
	if data, err = json.Marshal(rows); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func plantCopied(t *testing.T, d *daemon, place string, copied map[string]string) {
	t.Helper()
	state := map[string]map[string]string{}
	for id, p := range copied {
		state[id] = map[string]string{"from": id, "path": p}
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(place))
	dir := filepath.Join(d.cache, "copies")
	asService(t, "the state of the copy is in the cache of the service, which a user of its own may change", func() {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, hex.EncodeToString(sum[:8])+".json"), data, 0o600); err != nil {
			t.Fatal(err)
		}
	})
}

func waitListed(t *testing.T, d *daemon, place, want string) {
	t.Helper()
	var list string
	waitFor(t, "the list telling "+want, func() bool {
		list = d.mustMount("list")
		for line := range strings.Lines(list) {
			if strings.Contains(line, place) && strings.Contains(line, want) {
				return true
			}
		}
		return false
	})
}

func TestAPlaceOfAStreamKeepsTheFilesOfTheOwnerBelowIt(t *testing.T) {
	e := startEmu(t)
	workDocs(e)
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, map[string]string{"mine.txt": "mine", "own/x.txt": "x"})
	d.mustMount("add", "--mode", "download", "My Drive/Work/Docs", place)
	waitPlace(t, place, "a.txt", "a")
	if out := <-startStream(t, d, place); !strings.Contains(out, "bound") {
		t.Fatalf("mount mode stream answered %q", out)
	}
	d.stop()
	editRow(t, d, place, func(r *folderlist.Row) { r.Mode, r.ToStream, r.Over = folderlist.Download, true, false })
	plantCopied(t, d, place, map[string]string{"x1": "mine.txt", "x2": "own/x.txt"})
	d.start()
	waitListed(t, d, place, "not approved")
	d.mustMount("remove", place)
	requireContentAt(t, place+"/mine.txt", "mine")
	requireContentAt(t, place+"/own/x.txt", "x")
}

func TestAStreamTheHelperDidNotBindIsListedSo(t *testing.T) {
	e := startEmu(t)
	workDocs(e)
	d := newDaemon(t, e)
	d.start()
	place := filepath.Join(places(t, d), "s")
	d.mustMount("add", "My Drive/Work/Docs", place)
	waitFor(t, "the binding", func() bool { return bound(place) })
	d.stop()
	asRoot(t, "the place is a folder of root with a file of root", func() {
		if err := os.WriteFile(place+"/root.txt", []byte("root"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chown(place, 0, 0); err != nil {
			t.Fatal(err)
		}
	})
	editRow(t, d, place, func(r *folderlist.Row) { r.Over = true })
	d.start()
	waitListed(t, d, place, "not bound: ")
	if bound(place) {
		t.Fatal("the stream was bound over a folder of root")
	}
}
