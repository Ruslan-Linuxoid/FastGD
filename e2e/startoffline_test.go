//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func TestAFirstStartWithoutTheNetworkComesUpWhenItIsBack(t *testing.T) {
	e := startEmu(t)
	d := newDaemon(t, e)

	asService(t, "the sign-in is in the state of the service", func() {
		if err := os.WriteFile(filepath.Join(d.dir, "state", "token.email"), []byte(driveemulator.Email+"\n"),
			0o600); err != nil {
			t.Fatal(err)
		}
	})
	startWhenTheNetworkIsBack(t, e, d, "the first read of Drive waits for the network")
}

func TestAFirstStartWithNoEmailWaitsForTheNetwork(t *testing.T) {
	e := startEmu(t)
	startWhenTheNetworkIsBack(t, e, newDaemon(t, e), "the email of the account waits for the network")
}

func startWhenTheNetworkIsBack(t *testing.T, e *emu, d *daemon, waits string) {
	t.Helper()
	e.WriteFile(e.Root(), "a.txt", []byte("in Drive"))
	e.SetOffline(true)
	d.starting = func(out *syncBuffer) {
		out.waitFor(waits)
		e.SetOffline(false)
	}
	d.readyIn = time.Minute
	d.start()
	if !strings.Contains(d.out.String(), waits) {
		t.Fatalf("scenario not built: the start did not wait for the network:\n%s", d.out)
	}
	if got, err := os.ReadFile(d.path("a.txt")); err != nil || string(got) != "in Drive" {
		t.Fatalf("a.txt after the start: %q, %v", got, err)
	}
}

func (d *daemon) whileStarting() {
	if d.starting != nil {
		d.starting(d.out)
	}
}
