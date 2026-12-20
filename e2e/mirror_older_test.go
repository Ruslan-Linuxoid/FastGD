//go:build e2e

package e2e

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func olderState(t *testing.T, d *daemon, place string) {
	t.Helper()
	sum := sha256.Sum256([]byte(place))
	path := filepath.Join(d.cache, "copies", hex.EncodeToString(sum[:8])+".state.json")
	asService(t, "an older build of the service left the state of the copy in its cache so", func() {
		state := readState(t, path)
		for _, rec := range state {
			delete(rec, "ctime")
			delete(rec, "ino")
		}
		data, err := json.Marshal(state)
		if err = errors.Join(err, os.WriteFile(path, data, 0o600)); err != nil {
			t.Fatal(err)
		}
	})
}

func TestAMirrorOfAnOlderBuildSendsBackAFileOfAnotherContent(t *testing.T) {
	e := startEmu(t)
	mirror := e.Mkdir(e.Root(), "Mirror")
	m := e.WriteFile(mirror, "m.txt", []byte("mmmm"))
	left := e.WriteFile(mirror, "left.txt", []byte("llll"))
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, nil)
	startMirror(t, d, "My Drive/Mirror", place)
	waitPlace(t, place, "m.txt", "mmmm")
	waitPlace(t, place, "left.txt", "llll")
	d.stop()
	olderState(t, d, place)
	rewriteKeepingTime(t, place, "m.txt", "MINE")
	e.Delete(m)
	e.Delete(left)
	d.start()
	waitBackedUp(t, e, mirror, "m.txt", "MINE")
	waitPlace(t, place, "left.txt", "")
	requireContentAt(t, place+"/m.txt", "MINE")
}
