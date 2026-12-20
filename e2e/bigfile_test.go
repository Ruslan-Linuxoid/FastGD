//go:build e2e

package e2e

import (
	"bufio"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"math/rand/v2"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

const bigFileSize = 2 << 30

const bigFilePeak = 256 << 20

const bigBlock = 1 << 20

func startEmuOnDisk(t *testing.T, opts ...driveemulator.Option) *emu {
	t.Helper()
	opts = append([]driveemulator.Option{driveemulator.KeepContentIn(diskDir(t)), driveemulator.WithClock(fast)}, opts...)
	e := driveemulator.New(opts...)
	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)
	return &emu{Emulator: e, srv: srv}
}

func diskDir(t *testing.T) string {
	t.Helper()
	root := os.Getenv("FASTGD_E2E_DISK")
	if root == "" {
		return t.TempDir()
	}
	var dir string
	rooted(t, func() {
		var err error
		dir, err = os.MkdirTemp(root, strings.ReplaceAll(t.Name(), "/", "_")+"-")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chown(dir, testUID, testGID); err != nil {
			t.Fatal(err)
		}
	})
	t.Cleanup(func() {
		rooted(t, func() {
			if err := os.RemoveAll(dir); err != nil {
				t.Error(err)
			}
		})
	})
	return dir
}

func (d *daemon) peak() int64 {
	d.t.Helper()
	n, ok := memoryOf(d.cmd.Process.Pid, "VmHWM:")
	if !ok {
		d.t.Fatal("no VmHWM in the status of the daemon")
	}
	return n
}

func memoryOf(pid int, key string) (int64, bool) {
	f, err := os.Open(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if kib, ok := strings.CutPrefix(sc.Text(), key); ok {
			n, err := strconv.ParseInt(strings.TrimSpace(strings.TrimSuffix(kib, "kB")), 10, 64)
			return n << 10, err == nil
		}
	}
	return 0, false
}

func (d *daemon) watchMemory(phase string) func() {
	t, pid := d.t, d.cmd.Process.Pid
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		tick := fast.NewTicker(onFast(20 * time.Millisecond))
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C():
			}
			if n, ok := memoryOf(pid, "VmRSS:"); ok && n > bigFilePeak {
				t.Errorf("the daemon came to hold %d MiB while it %s, above %d", n>>20, phase, bigFilePeak>>20)
				_ = syscall.Kill(pid, syscall.SIGKILL)
				return
			}
		}
	}()
	var once sync.Once
	stop := func() { once.Do(func() { close(done); <-stopped }) }

	t.Cleanup(stop)
	return stop
}

type hasher struct {
	sum        hash.Hash
	full, free chan []byte
	done       chan struct{}
}

func newHasher() *hasher {
	h := &hasher{sum: md5.New(), full: make(chan []byte, 3), free: make(chan []byte, 3), done: make(chan struct{})}
	for range cap(h.free) {
		h.free <- make([]byte, bigBlock)
	}
	go func() {
		defer close(h.done)
		for b := range h.full {
			h.sum.Write(b)
			h.free <- b[:cap(b)]
		}
	}()
	return h
}

func (h *hasher) block() []byte { return <-h.free }

func (h *hasher) add(b []byte) { h.full <- b }

func (h *hasher) md5() []byte {
	close(h.full)
	<-h.done
	return h.sum.Sum(nil)
}

func writeBig(t *testing.T, path string) []byte {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	h := newHasher()
	rng := rand.NewChaCha8([32]byte{205})
	for range bigFileSize / bigBlock {
		block := h.block()
		_, _ = rng.Read(block)
		h.add(block)
		if _, err := f.Write(block); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return h.md5()
}

func md5Of(t *testing.T, path string) []byte {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := unix.Fadvise(int(f.Fd()), 0, 0, unix.FADV_DONTNEED); err != nil {
		t.Fatal(err)
	}
	h := newHasher()
	for {
		block := h.block()
		n, err := io.ReadFull(f, block)
		if n > 0 {
			h.add(block[:n])
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return h.md5()
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestABigFileGoesThroughWithFlatMemory(t *testing.T) {
	e := startEmuOnDisk(t)
	d := newDaemon(t, e)
	d.start()
	unwatch := d.watchMemory("wrote and uploaded 2 GiB")
	want := writeBig(t, d.path("big.bin"))
	if out, ok := syncNow(t, d); !ok {
		t.Fatalf("sync: %s", out)
	}

	var sum string
	var size int64
	for _, f := range e.All() {
		if f.Name == "big.bin" {
			sum, size, _ = e.Checksum(f.ID)
		}
	}
	if size != bigFileSize || sum != hex.EncodeToString(want) {
		t.Fatalf("Drive holds %d bytes of big.bin of md5 %s; want all of it", size, sum)
	}
	unwatch()
	if p := d.peak(); p > bigFilePeak {
		t.Errorf("the daemon held %d MiB at its peak while it wrote and uploaded 2 GiB, want at most %d", p>>20,
			bigFilePeak>>20)
	} else {
		t.Logf("the peak of the daemon while it wrote and uploaded 2 GiB: %d MiB", p>>20)
	}

	d.stop()
	asRoot(t, "the cache goes with its folder, which root made for the service", func() {
		if err := os.RemoveAll(d.cache); err != nil {
			t.Fatal(err)
		}
	})
	serviceDir(t, d.cache)
	d.start()
	unwatch = d.watchMemory("downloaded and read 2 GiB")
	if got := md5Of(t, d.path("big.bin")); string(got) != string(want) {
		t.Fatal("the file read back from Drive is not the one written")
	}
	unwatch()
	if p := d.peak(); p > bigFilePeak {
		t.Errorf("the daemon held %d MiB at its peak while it downloaded and read 2 GiB, want at most %d", p>>20,
			bigFilePeak>>20)
	} else {
		t.Logf("the peak of the daemon while it downloaded and read 2 GiB: %d MiB", p>>20)
	}
}
