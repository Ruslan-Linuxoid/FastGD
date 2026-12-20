//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

const (
	paceFolders = 50
	paceFiles   = 50
)

func walkOne(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

const warmNames = 300

func writeFiles(t *testing.T, dir string, folders bool) func() int {
	t.Helper()
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	wrote := make(chan int, 1)
	go func() {
		n := 0
		tick := fast.NewTicker(onFast(100 * time.Millisecond))
		defer tick.Stop()
		for {
			select {
			case <-stop:
				wrote <- n
				return
			case <-tick.C():
			}
			in := dir
			if folders {
				in = fmt.Sprintf("%s/d%d", dir, n)
				if err := os.Mkdir(in, 0o755); err != nil {
					t.Errorf("a folder of the copy: %v", err)
				}
			}
			if err := os.WriteFile(fmt.Sprintf("%s/%d.txt", in, n), []byte("copied"), 0o644); err != nil {
				t.Errorf("a write of a copied file: %v", err)
			}
			n++
		}
	}()
	stopWrites := sync.OnceValue(func() int {
		close(stop)
		return <-wrote
	})
	t.Cleanup(func() { stopWrites() })
	return stopWrites
}

func TestSecondNamesAnswerAtOnceWhileFilesAreWritten(t *testing.T) { paceWhileWritten(t, false) }

func TestSecondNamesAnswerAtOnceWhileFoldersAreCopied(t *testing.T) { paceWhileWritten(t, true) }

func paceWhileWritten(t *testing.T, folders bool) {
	t.Helper()
	e := startEmu(t)
	names := make([]string, 0, paceFolders*paceFiles)
	for i := range paceFolders {
		folder := e.Put(driveemulator.File{Name: fmt.Sprintf("D%02d", i), MimeType: driveemulator.MimeFolder,
			SharedWithMe: true})
		for j := range paceFiles {
			name := fmt.Sprintf("f%02d-%02d.txt", i, j)
			e.Put(driveemulator.File{Name: name, Parents: []string{folder}, Content: []byte(name), SharedWithMe: true})
			names = append(names, name)
		}
	}
	d := newDaemon(t, e)
	d.start()
	if got := len(dirNames(t, d.path("/Shared with me"))); got != paceFolders*(paceFiles+1) {
		t.Fatalf("Shared with me lists %d names, want %d", got, paceFolders*(paceFiles+1))
	}
	readAll(t, d, names[:warmNames])
	stopWrites := writeFiles(t, d.path("copy"), folders)
	took := statsFor(t, d, names, 5*time.Second)
	walked := time.Now()
	for _, name := range names {
		walkOne(t, d.path("/Shared with me/"+name))
	}
	walk := time.Since(walked)
	read := time.Now()
	readAll(t, d, names[:warmNames])
	reading := time.Since(read)
	n := stopWrites()
	slices.Sort(took)
	p99 := took[len(took)*99/100]
	t.Logf("%d stats, p50 %v, p99 %v, max %v; the walk of %d names %v, the read of %d cached %v; %d files written",
		len(took), took[len(took)/2], p99, took[len(took)-1], len(names), walk, warmNames, reading, n)

	t.Logf("%s 1 %d p50-ns %d p99-ns %d max-ns", t.Name(), took[len(took)/2], p99, took[len(took)-1])
	if n < 10 {
		t.Fatalf("only %d files were written meanwhile", n)
	}
	if p99 > 50*time.Millisecond {
		t.Errorf("p99 of a stat of a second name while files are written is %v, want 50ms at most", p99)
	}
	if walk+reading > 100*time.Second {
		t.Errorf("the walk and the read of the second names while files are written took %v and %v, want under 100s",
			walk, reading)
	}
}

func statsFor(t *testing.T, d *daemon, names []string, within time.Duration) []time.Duration {
	t.Helper()
	var took []time.Duration
	for end := fast.Now().Add(onFast(within)); fast.Now().Before(end); {
		at := time.Now()
		if _, err := os.Stat(d.path("/Shared with me/" + names[len(took)%len(names)])); err != nil {
			t.Fatal(err)
		}
		took = append(took, time.Since(at))
	}
	return took
}

func readAll(t *testing.T, d *daemon, names []string) {
	t.Helper()
	for _, name := range names {
		if got, err := os.ReadFile(d.path("/Shared with me/" + name)); err != nil || string(got) != name {
			t.Fatalf("%s reads %q, %v", name, got, err)
		}
	}
}
