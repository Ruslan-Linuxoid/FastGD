//go:build e2e

package e2e

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"os"
	"os/exec"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

const atomicSaves = 20

func TestTwentySavesThroughGioKeepTheFileAndWholeRevisions(t *testing.T) {
	e := startEmu(t)
	d := newDaemon(t, e)
	d.start()
	saved := map[string]bool{}
	save := func(i int) []byte {
		content := testenv.RandomBytes(10<<10+i*(1<<10), uint64(5794+i))
		sum := md5.Sum(content)
		saved[hex.EncodeToString(sum[:])] = true
		return content
	}
	if err := os.WriteFile(d.path("a.txt"), save(0), 0o644); err != nil {
		t.Fatal(err)
	}
	var id string
	waitFor(t, "Drive to hold the file", func() bool {
		f, ok := e.ByPath("a.txt")
		id = f.ID
		return ok
	})
	var last []byte
	for i := 1; i <= atomicSaves; i++ {
		last = save(i)
		cmd := exec.CommandContext(t.Context(), "gio", "save", d.path("a.txt"))
		cmd.Stdin = bytes.NewReader(last)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("gio save %d: %v\n%s", i, err, out)
		}
	}
	waitFor(t, "Drive to hold the last save", func() bool {
		f, ok := e.ByPath("a.txt")
		return ok && bytes.Equal(f.Content, last)
	})
	if f, _ := e.ByPath("a.txt"); f.ID != id {
		t.Fatalf("the file has the id %s in Drive after the saves, %s before", f.ID, id)
	}
	for _, r := range e.Revisions(id) {
		if !saved[r.MD5] {
			t.Fatalf("Drive holds the revision %s, none of the versions saved", r.ID)
		}
	}
}
