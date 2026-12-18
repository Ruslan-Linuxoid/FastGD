//go:build e2e

package e2e

import (
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

const walkKey = "fastgdSealWalk"

const claimWithin = 3*pollEvery + 5*time.Second

func TestAFolderLeftHalfWalkedIsSealedByAnotherMachine(t *testing.T) {
	e := startEmu(t)
	vault := e.Mkdir(e.Root(), "Vault")
	content := []byte("left open by a machine that went away")
	e.WriteFile(vault, "a.txt", content)
	e.Update(vault, func(f *driveemulator.File) {
		f.AppProperties = map[string]string{"fastgdSealFolder": "1",
			walkKey: "A " + strconv.FormatInt(time.Now().Add(-time.Hour).Unix(), 10)}
	})
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	waitSealed(t, e, key, content, "Vault", "a.txt")
}

func TestAFolderAnotherMachineWalksIsNotTaken(t *testing.T) {
	e := startEmu(t)
	vault := e.Mkdir(e.Root(), "Vault")
	e.WriteFile(vault, "a.txt", []byte("open while A walks"))
	a := newDaemon(t, e)
	key := sealKey(t, a)
	a.start()
	place := places(t, a) + "/vault"
	a.mustMount("add", "My Drive/Vault", place)

	release := sync.OnceFunc(e.HoldUploads())
	t.Cleanup(release)
	a.mustMount("seal", place)
	var mark string
	waitFor(t, "the mark of the walk of A", func() bool {
		f, _ := e.Get(vault)
		mark = f.AppProperties[walkKey]
		return mark != ""
	})
	b := newDaemon(t, e)
	copyKey(t, key, b)
	b.start()
	fast.Sleep(claimWithin)
	if f, _ := e.Get(vault); f.AppProperties[walkKey] != mark {
		t.Fatalf("the mark of the walk of A %q became %q", mark, f.AppProperties[walkKey])
	}
	if st := status(t, b); !strings.Contains(st, "dirty files:  0,") {
		t.Fatalf("the other machine sends files of a folder A walks:\n%s", st)
	}
	release()
}
