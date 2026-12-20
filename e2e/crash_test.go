//go:build e2e

package e2e

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
)

const crashSeedEnv = "E2E_CRASH_SEED"

type crashFile struct {
	want []byte

	maybe []byte

	made bool
}

func (d *daemon) kill() {
	d.t.Helper()
	_ = d.cmd.Process.Signal(syscall.SIGKILL)
	<-d.done
	if !strings.Contains(d.out.String(), endedLine(d.cmd.Process.Pid)) {
		d.t.Fatalf("the log of the daemon does not tell the end of its process:\n%s", d.out)
	}
	_ = syscall.Unmount(d.mnt, syscall.MNT_DETACH)
}

func TestKillInAMoveIntoLostAndFoundLosesNothing(t *testing.T) {
	for _, step := range filesystem.ShelveSteps() {
		t.Run(step, func(t *testing.T) { killAfterTheStepOfAMoveIntoLostAndFound(t, step) })
	}
}

func killAfterTheStepOfAMoveIntoLostAndFound(t *testing.T, step string) {
	t.Helper()
	e := startEmu(t)
	content := testenv.RandomBytes(300<<10, 90)
	id := e.WriteFile(e.Mkdir(e.Root(), "docs"), "a.bin", content)
	d := newDaemon(t, e)
	d.dieAfter = step
	d.start()
	changed, want := editWhileDriveChanges(t, e, d, id, content)
	waitFor(t, "the daemon to kill itself after the step", func() bool { return !d.running() })
	d.kill()
	d.dieAfter = ""
	d.start()
	lost := d.path("/Lost and Found (FastGD)/My Drive/docs")
	waitFor(t, "the local version in Lost and Found", func() bool {
		names, _ := filepath.Glob(lost + "/a (conflict *).bin")
		if len(names) != 1 {
			return false
		}
		got, err := os.ReadFile(names[0])
		return err == nil && bytes.Equal(got, want)
	})
	if got, err := os.ReadFile(d.path("docs/a.bin")); err != nil || !bytes.Equal(got, changed) {
		t.Fatalf("the file does not read as the version put in Drive: %v", err)
	}
	if got, _ := e.Get(id); !bytes.Equal(got.Content, changed) {
		t.Fatal("the edit went over the version put in Drive after it")
	}
}

func editWhileDriveChanges(t *testing.T, e *emu, d *daemon, id string, content []byte) (changed, want []byte) {
	t.Helper()
	f, err := os.OpenFile(d.path("docs/a.bin"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(f); err != nil {
		t.Fatal(err)
	}
	patch := testenv.RandomBytes(1<<10, 91)
	if _, err := f.WriteAt(patch, 100<<10); err != nil {
		t.Fatal(err)
	}
	changed = testenv.RandomBytes(50<<10, 92)
	e.Update(id, func(f *driveemulator.File) { f.Content = changed })
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	want = append([]byte(nil), content...)
	copy(want[100<<10:], patch)
	return changed, want
}

func TestKillWhileGivingWayToDriveLeavesTheFileReadable(t *testing.T) {
	e := startEmu(t)
	id := e.WriteFile(e.Root(), "a.bin", testenv.RandomBytes(300<<10, 1470))

	var open atomic.Bool
	var sends, through atomic.Int32
	e.SetUploadFault(func(name string) int {
		if name != "a.bin" {
			return 0
		}
		sends.Add(1)
		if open.Load() {
			through.Add(1)
			return 0
		}
		return http.StatusServiceUnavailable
	})
	d := newDaemon(t, e)
	d.dieAfter = filesystem.TakeRemoteStep
	d.start()
	f, err := os.OpenFile(d.path("a.bin"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("edit"), 100); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the send of the edit to Drive", func() bool { return sends.Load() > 0 })
	if err := os.Remove(d.path("a.bin")); err != nil {
		t.Fatal(err)
	}
	theirs := testenv.RandomBytes(50<<10, 1471)
	e.Update(id, func(f *driveemulator.File) { f.Content = theirs })
	waitFor(t, "the daemon to kill itself after the step", func() bool {
		if through.Load() > 0 {
			t.Fatal("a send of a.bin reached Drive before the step: no conflict is left to take a step in")
		}
		return !d.running()
	})
	d.kill()
	d.dieAfter = ""
	open.Store(true)
	d.start()
	waitFor(t, "the file to read as Drive's version", func() bool {
		got, err := os.ReadFile(d.path("a.bin"))
		return err == nil && bytes.Equal(got, theirs)
	})
}

func requireKillInRestoreLosesNothing(t *testing.T, step string) {
	t.Helper()
	e := startEmu(t)
	content := testenv.RandomBytes(300<<10, 1472)
	id := e.WriteFile(e.Root(), "a.bin", content)
	d := newDaemon(t, e)
	d.start()
	f, err := os.OpenFile(d.path("a.bin"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("edit"), 100); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	d.kill()
	theirs := testenv.RandomBytes(50<<10, 1473)
	e.Update(id, func(f *driveemulator.File) { f.Content = theirs })
	asService(t, "the mark of a state set aside is in the cache of the service", func() {
		if err := os.WriteFile(filepath.Join(d.cache, "untrusted"), []byte("for the test\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	})

	d.dieAfter = step
	cmd := d.command()
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err == nil || !strings.Contains(out.String(), "kills itself") {
		t.Fatalf("the daemon did not kill itself in the restore (%v):\n%s", err, out.String())
	}
	d.dieAfter = ""
	d.start()
	want := append([]byte(nil), content...)
	copy(want[100:], "edit")
	names := waitChangeInLostAndFound(t, d, want)
	if len(names) != 1 {
		t.Fatalf("Lost and Found holds %q, want the change once", names)
	}
	if got, err := os.ReadFile(d.path("a.bin")); err != nil || !bytes.Equal(got, theirs) {
		t.Fatalf("the file does not read as Drive's version: %v", err)
	}
}

func waitChangeInLostAndFound(t *testing.T, d *daemon, want []byte) []string {
	t.Helper()
	var names []string
	waitFor(t, "the change in Lost and Found", func() bool {
		names, _ = filepath.Glob(d.path("/Lost and Found (FastGD)/My Drive") + "/a (conflict *).bin")
		for _, n := range names {
			if got, err := os.ReadFile(n); err == nil && bytes.Equal(got, want) {
				return true
			}
		}
		return false
	})
	return names
}

func TestKillInARestoreIntoLostAndFoundLosesNothing(t *testing.T) {
	for _, step := range filesystem.RestoreSteps() {
		t.Run(step, func(t *testing.T) {
			requireKillInRestoreLosesNothing(t, step)
		})
	}
}
