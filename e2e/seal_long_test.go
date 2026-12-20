//go:build e2e

package e2e

import (
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/mountcommands"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
)

func TestALongSealEndsWhileTheListAnswers(t *testing.T) {
	e := startEmu(t)
	vault := e.Mkdir(e.Root(), "Vault")
	e.WriteFile(vault, "a.txt", []byte("the content of a"))
	d := newDaemon(t, e)
	key := sealKey(t, d)
	walk := mountcommands.AnswerWait + 5*time.Second
	d.env = append(d.env, "FASTGD_PAUSE_AT="+filesystem.SealWalkStep+"="+walk.String())
	d.start()
	place := places(t, d) + "/vault"
	d.mustMount("add", "My Drive/Vault", place)
	sealed := make(chan string, 1)
	began := time.Now()
	go func() {
		out, err := d.mountCmd("seal", place)
		if err != nil {
			out += err.Error()
		}
		sealed <- out
	}()
	d.waitLog("the daemon waits at the step")
	listed := time.Now()
	if out := d.mustMount("list"); !strings.Contains(out, place) {
		t.Fatalf("mount list during the seal shows %q", out)
	}
	if took := time.Since(listed); took > mountcommands.AnswerWait {
		t.Fatalf("mount list took %s during the seal", took)
	}
	if out := <-sealed; !strings.Contains(out, "sealed") {
		t.Fatalf("the long seal answered %q", out)
	}
	if took := time.Since(began); took < walk {
		t.Fatalf("the seal took %s, less than the walk held at %s: the pause did not hold it", took, walk)
	}
	waitSealed(t, e, key, []byte("the content of a"), "Vault", "a.txt")
}
