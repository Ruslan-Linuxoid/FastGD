//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

func downloadTurnedStream(t *testing.T, d *daemon, place string) {
	t.Helper()
	if out := <-startStream(t, d, place); !strings.Contains(out, "bound") {
		t.Fatalf("mount mode stream answered %q", out)
	}
	d.mustMount("remove", place)
}

func requireGone(t *testing.T, place, name string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(place, name)); !os.IsNotExist(err) {
		t.Fatalf("%s of the copy stayed at the place: %v", name, err)
	}
}

func TestADownloadTurnedStreamLeavesAFileOfTheSameSizeAndTime(t *testing.T) {
	e := startEmu(t)
	docs := workDocs(e)
	e.WriteFile(docs, "edited.txt", []byte("drive"))
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, map[string]string{"mine.txt": "mine"})
	d.mustMount("add", "--mode", "download", "My Drive/Work/Docs", place)
	waitPlace(t, place, "a.txt", "a")
	waitPlace(t, place, "edited.txt", "drive")
	waitRecorded(t, d, place, "a.txt", "edited.txt")
	rewriteKeepingTime(t, place, "edited.txt", "MINE!")
	if err := os.Chmod(filepath.Join(place, "a.txt"), 0o600); err != nil {
		t.Fatal(err)
	}
	downloadTurnedStream(t, d, place)
	requireContentAt(t, place+"/edited.txt", "MINE!")
	requireContentAt(t, place+"/mine.txt", "mine")
	requireGone(t, place, "a.txt")
}

func TestADownloadOfAnOlderBuildLeavesAFileOfAnotherContent(t *testing.T) {
	e := startEmu(t)
	docs := workDocs(e)
	e.WriteFile(docs, "edited.txt", []byte("drive"))
	e.WriteFile(docs, "oldest.txt", []byte("drive"))
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, nil)
	d.mustMount("add", "--mode", "download", "My Drive/Work/Docs", place)
	waitPlace(t, place, "a.txt", "a")
	waitPlace(t, place, "edited.txt", "drive")
	waitPlace(t, place, "oldest.txt", "drive")
	waitRecorded(t, d, place, "a.txt", "edited.txt", "oldest.txt")
	d.stop()
	asService(t, "an older build of the service left the state of the copy in its cache so", func() {
		stripSeen(t, strings.TrimSuffix(folderlist.StateFile(d.cache, place), ".state.json"), "oldest.txt")
	})
	rewriteKeepingTime(t, place, "edited.txt", "MINE!")
	rewriteKeepingTime(t, place, "oldest.txt", "MINE!")
	d.start()
	downloadTurnedStream(t, d, place)
	requireContentAt(t, place+"/edited.txt", "MINE!")
	requireContentAt(t, place+"/oldest.txt", "MINE!")
	requireGone(t, place, "a.txt")
}

func stripSeen(t *testing.T, base, oldest string) {
	t.Helper()
	old := map[string]map[string]any{}
	for path, rec := range readState(t, base+".state.json") {
		id, ok := rec["id"].(string)
		if _, seen := rec["ino"]; !ok || !seen && rec["mtime"] != nil {
			t.Fatalf("a record of a download keeps no fileId, or no inode of a file: %v", rec)
		}
		was := map[string]any{"from": path, "path": path, "version": rec["md5"], "size": rec["size"],
			"mtime": rec["mtime"]}
		if from, ok := rec["drive"]; ok {
			was["from"] = from
		}
		if path == oldest {
			delete(was, "size")
			delete(was, "mtime")
		}
		old[id] = was
	}
	data, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	err = errors.Join(os.WriteFile(base+".json", data, 0o600), os.Remove(base+".state.json"))
	if err != nil {
		t.Fatal(err)
	}
}

func waitRecorded(t *testing.T, d *daemon, place string, names ...string) {
	t.Helper()
	waitFor(t, "the pass of the copy recording "+strings.Join(names, ", "), func() bool {
		state, ok := stateOf(t, d, place)
		for _, name := range names {
			_, there := state[name]
			ok = ok && there
		}
		return ok
	})
}

func stateOf(t *testing.T, d *daemon, place string) (map[string]json.RawMessage, bool) {
	t.Helper()
	var data []byte
	var err error
	asService(t, "the state of the copy is in the cache of the service", func() {
		data, err = os.ReadFile(folderlist.StateFile(d.cache, place))
	})
	var state map[string]json.RawMessage
	return state, err == nil && json.Unmarshal(data, &state) == nil
}

func readState(t *testing.T, path string) map[string]map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var state map[string]map[string]any
	if err := dec.Decode(&state); err != nil {
		t.Fatal(err)
	}
	return state
}
