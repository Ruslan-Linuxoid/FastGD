//go:build e2e

package e2e

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

const (
	headFiles    = 8
	headFileSize = 8 << 20
)

func askedOf(t *testing.T, e *emu, ways map[string]string) map[string]int64 {
	t.Helper()
	asked := map[string]int64{}
	for _, r := range e.Requests() {
		if r.Query.Get("alt") != "media" {
			continue
		}
		var from, to int64
		if _, err := fmt.Sscanf(r.Range, "bytes=%d-%d", &from, &to); err != nil {
			t.Fatalf("a download with the range %q: %v", r.Range, err)
		}
		for id, way := range ways {
			if strings.Contains(r.Path, id) {
				asked[way] += to - from + 1
			}
		}
	}
	return asked
}

func readHead(t *testing.T, path string, flags int) {
	t.Helper()
	fd, err := syscall.Open(path, syscall.O_RDONLY|flags, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Close(fd) }()

	raw := make([]byte, 2*4096)
	pad := (4096 - int(uintptr(unsafe.Pointer(&raw[0]))%4096)) % 4096
	if n, err := syscall.Read(fd, raw[pad:pad+4096]); err != nil || n != 4096 {
		t.Fatalf("read the head of %s: %d bytes, %v", path, n, err)
	}
}

func TestAHeadReadDownloadsNoMoreThanTheWindowOfTheDaemon(t *testing.T) {
	e := startEmu(t)
	rng := rand.New(rand.NewPCG(670, 670))
	content := make([]byte, headFileSize)
	for i := range content {
		content[i] = byte(rng.Uint32())
	}
	ids := map[string]string{}
	for _, way := range []string{"cached", "direct"} {
		for i := range headFiles {
			name := fmt.Sprintf("%s-%d.bin", way, i)
			ids[e.WriteFile(e.Root(), name, content)] = way
		}
	}
	d := newDaemon(t, e)
	d.start()
	e.ResetRequests()
	for i := range headFiles {
		readHead(t, d.path(fmt.Sprintf("cached-%d.bin", i)), 0)
		readHead(t, d.path(fmt.Sprintf("direct-%d.bin", i)), syscall.O_DIRECT)
	}

	d.stop()
	by := askedOf(t, e, ids)
	t.Logf("the heads of %d files asked Drive for %d bytes through the page cache and %d past it",
		headFiles, by["cached"], by["direct"])
	if by["cached"] > by["direct"] {
		t.Errorf("the heads of %d files read through the page cache downloaded %d bytes, past it %d: "+
			"the readahead of the kernel downloads more than the window of the daemon", headFiles, by["cached"],
			by["direct"])
	}
}
