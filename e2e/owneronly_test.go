//go:build e2e

package e2e

import (
	"testing"
)

func TestTheServiceMountsWhatOnlyTheOwnerMayOpen(t *testing.T) {
	e := startEmu(t)
	dir := e.Mkdir(e.Root(), "private")
	e.WriteFile(dir, "note.txt", []byte("for the owner"))
	setFuseConf(t, "user_allow_other\n")
	d := newDaemon(t, e)
	d.start()
	cmd := ownerCmd(t, "cat", d.path("private/note.txt"))
	if out, err := cmd.CombinedOutput(); err != nil || string(out) != "for the owner" {
		t.Fatalf("cat as the owner: %v: %q", err, out)
	}
}
