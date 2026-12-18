//go:build e2e

package e2e

import (
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

const uploadKillFiles = 500

func TestKillAmidTheUploadOf500FilesLosesAndDoublesNone(t *testing.T) {
	e := startEmu(t)
	d := newDaemon(t, e)
	d.start()
	if err := os.Mkdir(d.path("up"), 0o755); err != nil {
		t.Fatal(err)
	}
	e.SetUploadPace(50*time.Millisecond, 0)
	want := writeUploadKillFiles(t, d)
	stored := func() int {
		up, ok := e.ByPath("up")
		if !ok {
			return 0
		}
		return len(e.Children(up.ID))
	}
	waitFor(t, "Drive to store 100 of the files", func() bool { return stored() >= 100 })
	d.kill()
	if n := stored(); n >= uploadKillFiles {
		t.Fatalf("Drive stored all %d files before the kill", n)
	}
	e.SetUploadPace(0, 0)
	d.start()
	up, _ := e.ByPath("up")
	waitFor(t, "Drive to hold every file", func() bool {
		names := map[string]bool{}
		for _, k := range e.Children(up.ID) {
			names[k.Name] = true
		}
		return len(names) == uploadKillFiles
	})
	kids := e.Children(up.ID)
	if len(kids) != uploadKillFiles {
		t.Fatalf("Drive holds %d files for %d", len(kids), uploadKillFiles)
	}
	for _, k := range kids {
		if f, ok := e.Get(k.ID); !ok || sha256.Sum256(f.Content) != want[f.Name] {
			t.Fatalf("Drive holds %s with other bytes than were written", k.Name)
		}
	}
}

func writeUploadKillFiles(t *testing.T, d *daemon) map[string][sha256.Size]byte {
	t.Helper()
	want := map[string][sha256.Size]byte{}
	for i := range uploadKillFiles {
		name := fmt.Sprintf("f%03d.bin", i)
		content := testenv.RandomBytes(1+i*97%(64<<10), uint64(5790+i))
		if err := os.WriteFile(d.path("up/"+name), content, 0o644); err != nil {
			t.Fatal(err)
		}
		want[name] = sha256.Sum256(content)
	}
	return want
}
