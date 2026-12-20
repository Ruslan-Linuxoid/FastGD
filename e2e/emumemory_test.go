package e2e

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"
)

const emuMemoryLimit = 256 << 20

func watchEmuMemory(t *testing.T, e *emu) func() {
	t.Helper()
	done := make(chan struct{})
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		for {
			select {
			case <-done:
				return
			case <-fast.After(onFast(time.Second)):
			}
			anon, _ := memoryOf(os.Getpid(), "RssAnon:")
			shmem, _ := memoryOf(os.Getpid(), "RssShmem:")
			if anon+shmem > emuMemoryLimit {
				t.Errorf("the test holds %d MiB of anon and %d MiB of shmem, past %d MiB: "+
					"largest files of the emulator %v, uploads %d bytes",
					anon>>20, shmem>>20, emuMemoryLimit>>20, largestFiles(e, 5), e.SessionBytes())
				return
			}
		}
	}()
	return func() {
		close(done)
		<-ended
	}
}

func largestFiles(e *emu, n int) []string {
	type file struct {
		name string
		size int64
	}
	var all []file
	for _, f := range e.All() {
		if _, size, ok := e.Checksum(f.ID); ok {
			all = append(all, file{f.Name, size})
		}
	}
	slices.SortFunc(all, func(a, b file) int { return cmp.Compare(b.size, a.size) })
	all = all[:min(n, len(all))]
	out := make([]string, 0, len(all))
	for _, f := range all {
		out = append(out, fmt.Sprintf("%s=%d", f.name, f.size))
	}
	return out
}
