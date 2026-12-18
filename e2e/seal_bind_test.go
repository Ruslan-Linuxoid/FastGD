//go:build e2e

package e2e

import (
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

func TestASealedFolderIsBoundThoughAPollTellsOfItMeanwhile(t *testing.T) {
	e := startEmu(t)
	e.Mkdir(e.Root(), "Vault")
	d := newDaemon(t, e)
	sealKey(t, d)
	d.env = append(d.env, "FASTGD_PAUSE_AT="+roothelper.StepBeforeMount+"=2s")
	d.start()
	d.mustMount("add", "--seal", "My Drive/Vault", places(t, d)+"/vault")
	if !strings.Contains(d.out.String(), "the daemon waits at the step") {
		t.Fatal("the helper never waited at roothelper.StepBeforeMount")
	}
}
