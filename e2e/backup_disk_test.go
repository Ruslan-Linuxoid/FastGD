//go:build e2e

package e2e

import (
	"fmt"
	"syscall"
	"testing"
)

func mountDisk(t *testing.T, place string) {
	t.Helper()
	opts := fmt.Sprintf("size=16m,mode=0755,uid=%d,gid=%d", testUID, testGID)
	if err := syscall.Mount("tmpfs", place, "tmpfs", 0, opts); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Unmount(place, syscall.MNT_DETACH) })
}

func TestTheDiskOfABackupUnmountsWhileTheDaemonRuns(t *testing.T) {
	e := startEmu(t)
	backup := e.Mkdir(e.Root(), "Backup")
	d := newDaemon(t, e)
	d.start()
	place := copyPlace(t, d, nil)
	mountDisk(t, place)
	writePlace(t, place, "a.txt", "a")
	startBackup(t, d, "My Drive/Backup", place)
	waitBackedUp(t, e, backup, "a.txt", "a")
	if err := syscall.Unmount(place, 0); err != nil {
		t.Fatalf("the disk of the place does not unmount while the daemon runs: %v", err)
	}
	mountDisk(t, place)
	writePlace(t, place, "b.txt", "b")
	waitBackedUp(t, e, backup, "b.txt", "b")
}
