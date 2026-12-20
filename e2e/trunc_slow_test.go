//go:build e2e

package e2e

import (
	"os"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

const truncPause = 30 * time.Second

func TestACutFileWrittenSlowlyReachesDriveWhole(t *testing.T) {
	for name, trunc := range map[string]bool{"O_TRUNC": true, "ftruncate": false} {
		t.Run(name, func(t *testing.T) {
			e := startEmu(t)
			e.WriteFile(e.Root(), "f.bin", testenv.RandomBytes(64<<10, 590))
			d := newDaemon(t, e)
			d.start()
			fd := openCut(t, d.path("f.bin"), trunc)
			content := testenv.RandomBytes(48<<10, 591)
			for off := 0; off < len(content); off += 16 << 10 {
				fast.Sleep(truncPause)
				requireNotEmptyInDrive(t, e)
				if _, err := fd.WriteAt(content[off:off+16<<10], int64(off)); err != nil {
					t.Fatal(err)
				}
			}
			fast.Sleep(truncPause)
			requireNotEmptyInDrive(t, e)
			if err := fd.Close(); err != nil {
				t.Fatal(err)
			}
			waitInDrive(t, e, content, "f.bin")
		})
	}
}

func openCut(t *testing.T, path string, trunc bool) *os.File {
	t.Helper()
	flags := os.O_RDWR
	if trunc {
		flags |= os.O_TRUNC
	}
	fd, err := os.OpenFile(path, flags, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = fd.Close() })
	if !trunc {
		if err := fd.Truncate(0); err != nil {
			t.Fatal(err)
		}
	}
	return fd
}

func requireNotEmptyInDrive(t *testing.T, e *emu) {
	t.Helper()
	if f, ok := e.ByPath("f.bin"); !ok || len(f.Content) == 0 {
		t.Fatalf("while the cut file is open Drive holds f.bin empty or not at all: %v", ok)
	}
}
