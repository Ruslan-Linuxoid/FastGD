//go:build e2e

package e2e

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
)

func twoMachines(t *testing.T, e *emu) (one, other *daemon, key string) {
	t.Helper()
	one = newDaemon(t, e)
	key = sealKey(t, one)
	other = newDaemon(t, e)
	copyKey(t, key, other)
	one.start()
	other.start()
	return one, other, key
}

func settled(t *testing.T, d *daemon) {
	t.Helper()
	waitFor(t, "nothing for Drive on "+d.dir, func() bool {
		st := status(t, d)
		return strings.Contains(st, "waiting:      0 operations") && strings.Contains(st, "dirty files:  0,") &&
			!strings.Contains(st, "sealing:")
	})
}

func TestTwoMachinesSealingOneFileAtOnceLeaveNoCopy(t *testing.T) {
	e := startEmu(t)
	vault := e.Mkdir(e.Root(), "Vault")
	e.Update(vault, func(f *driveemulator.File) { f.AppProperties = map[string]string{"fastgdSealFolder": "1"} })
	one, other, key := twoMachines(t, e)

	release := sync.OnceFunc(e.HoldUploads())
	t.Cleanup(release)
	secret := []byte("open in a folder marked to seal, as the web interface leaves it")
	id := e.WriteFile(vault, "s.txt", secret)
	waitFor(t, "the file taken to seal on both machines", func() bool {
		return strings.Contains(status(t, one), "dirty files:  1,") && strings.Contains(status(t, other), "dirty files:  1,")
	})
	release()
	waitSealed(t, e, key, secret, "Vault", "s.txt")
	for _, d := range []*daemon{one, other} {
		settled(t, d)
		waitFor(t, "the sealed file read open on "+d.dir, func() bool {
			got, err := os.ReadFile(d.path("Vault/s.txt"))
			return err == nil && bytes.Equal(got, secret)
		})
	}
	if n := len(e.Revisions(id)); n > 2 {
		t.Fatalf("Drive keeps %d revisions of the file, want two at most", n)
	}
	for _, d := range []*daemon{one, other} {
		if _, err := os.Stat(filepath.Join(d.mnt, drivekinds.LostName)); err == nil {
			t.Fatalf("Lost and Found of %s keeps a copy", d.dir)
		}
	}
}
