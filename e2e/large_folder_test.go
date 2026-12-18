//go:build e2e && bench

package e2e

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

const largeFolderFiles = 10000

func TestTheListingOfALargeFolderIsTimed(t *testing.T) {
	e := startEmu(t)
	big := e.Mkdir(e.Root(), "big")
	for i := range largeFolderFiles {
		e.WriteFile(big, fmt.Sprintf("f%06d.bin", i), nil)
	}
	content := testenv.RandomBytes(4<<20, 581)
	e.WriteFile(big, "read.bin", content)
	d := newDaemon(t, e)
	began := time.Now()
	d.start()
	t.Logf("start with the first load of %d items: %v", largeFolderFiles+2, time.Since(began))
	for _, run := range []string{"first", "again"} {
		began := time.Now()
		out, err := exec.CommandContext(t.Context(), "ls", "-l", d.path("big")).Output()
		took := time.Since(began)
		if err != nil {
			t.Fatal(err)
		}

		if n := strings.Count(string(out), "\n") - 1; n != largeFolderFiles+1 {
			t.Fatalf("ls -l %s listed %d files, not %d", run, n, largeFolderFiles+1)
		}
		t.Logf("ls -l of %d files, %s: %v", largeFolderFiles+1, run, took)
	}
	requireMiddleRead(t, d.path("big/read.bin"), content)
}

func requireMiddleRead(t *testing.T, path string, content []byte) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	off := len(content)/2 - 512<<10
	got := make([]byte, 1<<20)
	began := time.Now()
	if _, err := f.ReadAt(got, int64(off)); err != nil {
		t.Fatal(err)
	}
	t.Logf("read of 1 MiB from the middle of a file of 4 MiB: %v", time.Since(began))
	if !bytes.Equal(got, content[off:off+1<<20]) {
		t.Fatal("the read from the middle of the file holds other bytes")
	}
}
