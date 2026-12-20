//go:build e2e

package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/modeswitch"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
)

func approvedModes(t *testing.T, d *daemon, place string) []string {
	t.Helper()
	var list []rootfiles.Place
	asRoot(t, "root's list and journal are root's alone, as the package keeps them", func() {
		readJSON(t, filepath.Join(d.dir, "helper", "places.json"), &list)
	})
	var modes []string
	for _, pl := range list {
		if pl.Target == place {
			modes = append(modes, pl.Mode.Name())
		}
	}
	return modes
}

func begunSwitches(t *testing.T, d *daemon) []rootfiles.Switch {
	t.Helper()
	var list []rootfiles.Switch
	asRoot(t, "root's list and journal are root's alone, as the package keeps them", func() {
		readJSON(t, filepath.Join(d.dir, "helper", "switches.json"), &list)
	})
	return list
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return
	}
	if err == nil {
		err = json.Unmarshal(data, v)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestAChangeFromDownloadToStreamCutAfterSendingIsTakenToItsEnd(t *testing.T) {
	cutAChangeOfMode(t, "download", "stream", modeswitch.StepSending)
}

func TestAChangeFromDownloadToStreamCutAfterEmptyingIsTakenToItsEnd(t *testing.T) {
	cutAChangeOfMode(t, "download", "stream", modeswitch.StepEmptying)
}

func TestAChangeFromDownloadToStreamCutAfterBindingIsTakenToItsEnd(t *testing.T) {
	cutAChangeOfMode(t, "download", "stream", modeswitch.StepBinding)
}

func TestAChangeFromMirrorToStreamCutAfterSendingIsTakenToItsEnd(t *testing.T) {
	cutAChangeOfMode(t, "mirror", "stream", modeswitch.StepSending)
}

func TestAChangeFromMirrorToStreamCutAfterEmptyingIsTakenToItsEnd(t *testing.T) {
	cutAChangeOfMode(t, "mirror", "stream", modeswitch.StepEmptying)
}

func TestAChangeFromMirrorToStreamCutAfterBindingIsTakenToItsEnd(t *testing.T) {
	cutAChangeOfMode(t, "mirror", "stream", modeswitch.StepBinding)
}

func TestAChangeFromBackupToStreamCutAfterSendingIsTakenToItsEnd(t *testing.T) {
	cutAChangeOfMode(t, "backup", "stream", modeswitch.StepSending)
}

func TestAChangeFromBackupToStreamCutAfterEmptyingIsTakenToItsEnd(t *testing.T) {
	cutAChangeOfMode(t, "backup", "stream", modeswitch.StepEmptying)
}

func TestAChangeFromBackupToStreamCutAfterBindingIsTakenToItsEnd(t *testing.T) {
	cutAChangeOfMode(t, "backup", "stream", modeswitch.StepBinding)
}

func TestAChangeFromMirrorToBackupCutAfterSavingIsTakenToItsEnd(t *testing.T) {
	cutAChangeOfMode(t, "mirror", "backup", modeswitch.StepSaving)
}

func TestAChangeFromMirrorToDownloadCutAfterSavingIsTakenToItsEnd(t *testing.T) {
	cutAChangeOfMode(t, "mirror", "download", modeswitch.StepSaving)
}

func TestAChangeFromStreamToMirrorCutAfterUnbindingIsTakenToItsEnd(t *testing.T) {
	cutAChangeOfMode(t, "stream", "mirror", modeswitch.StepUnbinding)
}

func TestAChangeFromStreamToMirrorCutAfterCheckingIsTakenToItsEnd(t *testing.T) {
	cutAChangeOfMode(t, "stream", "mirror", modeswitch.StepChecking)
}

func TestAChangeFromStreamToMirrorCutAfterSavingIsTakenToItsEnd(t *testing.T) {
	cutAChangeOfMode(t, "stream", "mirror", modeswitch.StepSaving)
}

func TestAChangeFromStreamToDownloadCutAfterUnbindingIsTakenToItsEnd(t *testing.T) {
	cutAChangeOfMode(t, "stream", "download", modeswitch.StepUnbinding)
}

func TestAChangeFromStreamToDownloadCutAfterCheckingIsTakenToItsEnd(t *testing.T) {
	cutAChangeOfMode(t, "stream", "download", modeswitch.StepChecking)
}

func TestAChangeFromStreamToDownloadCutAfterSavingIsTakenToItsEnd(t *testing.T) {
	cutAChangeOfMode(t, "stream", "download", modeswitch.StepSaving)
}

func cutAChangeOfMode(t *testing.T, from, to, step string) {
	t.Helper()
	e := startEmu(t)
	docs := workDocs(e)
	d := newDaemon(t, e)
	d.dieAfter = modeswitch.FaultPrefix + step
	d.start()
	var own map[string]string
	if from == "download" {
		own = map[string]string{"mine.txt": "mine"}
	}
	place := copyPlace(t, d, own)
	if from == "backup" {

		writePlace(t, place, "b.txt", "made at the place")
	}
	d.mustMount("add", "--mode", from, "My Drive/Work/Docs", place)
	if from == "backup" {
		waitFor(t, "b.txt in Drive", func() bool { return holds(e, docs, "b.txt", "made at the place") })
	} else {
		waitPlace(t, place, "a.txt", "a")
	}
	if from == "mirror" {
		writeAtAMirror(t, e, docs, place, to)
	}
	m := startMode(t, d, place, to)
	waitFor(t, "the daemon to kill itself after the step "+step, m.unless(t, func() bool { return !d.running() }))
	d.kill()
	if got := begunSwitches(t, d); len(got) != 1 || got[0].Step != step {
		t.Fatalf("after the kill the journal keeps %+v, want the change at the step %s", got, step)
	}
	d.dieAfter = ""
	d.start()

	waitFor(t, "the change of mode taken to its end", keepingState(t, d, place, func() bool {
		return len(begunSwitches(t, d)) == 0 && bound(place) == (to == "stream") &&
			strings.Contains(d.mustMount("list"), "\t"+to+"\tbound")
	}))
	requireChangeEnded(t, e, d, docs, place, from, to)
}

func writeAtAMirror(t *testing.T, e *emu, docs, place, to string) {
	t.Helper()
	writePlace(t, place, "m.txt", "made at the place")
	if to == "download" {
		waitFor(t, "m.txt in Drive", func() bool { return holds(e, docs, "m.txt", "made at the place") })
	}
}

func requireChangeEnded(t *testing.T, e *emu, d *daemon, docs, place, from, to string) {
	t.Helper()
	if got := approvedModes(t, d, place); !slices.Equal(got, []string{to}) {
		t.Errorf("the place is approved for %q, want %s alone", got, to)
	}
	if out := d.mustMount("list"); !strings.Contains(out, "\t"+to+"\tbound") {
		t.Errorf("mount list shows %q, want the mode %s with no step", out, to)
	}
	waitPlace(t, place, "a.txt", "a")
	if !holds(e, docs, "a.txt", "a") {
		t.Error("a.txt is not in Drive as it was")
	}
	requireMadeInDrive(t, e, docs, from, to)
	if from == "download" {
		d.mustMount("remove", place)
		requireContentAt(t, place+"/mine.txt", "mine")
	}
}

func requireMadeInDrive(t *testing.T, e *emu, docs, from, to string) {
	t.Helper()
	name := map[string]string{"mirror": "m.txt", "backup": "b.txt"}[from]
	if name == "" {
		return
	}
	if to != "stream" {
		waitFor(t, name+" in Drive", func() bool { return holds(e, docs, name, "made at the place") })
	}
	if !holds(e, docs, name, "made at the place") {
		t.Errorf("the file made at the place of the %s is not in Drive", from)
	}
}

func TestAChangeIntoAStreamEndsWithTheBinding(t *testing.T) {
	e := startEmu(t)
	docs := workDocs(e)
	d := newDaemon(t, e)
	d.dieAfter = modeswitch.FaultPrefix + modeswitch.FaultBound
	d.start()
	place := copyPlace(t, d, nil)
	d.mustMount("add", "--mode", "download", "My Drive/Work/Docs", place)
	waitPlace(t, place, "a.txt", "a")
	m := startMode(t, d, place, "stream")
	waitFor(t, "the daemon to kill itself once the folder is bound", m.unless(t, func() bool { return !d.running() }))
	d.kill()
	if got := begunSwitches(t, d); len(got) != 0 {
		t.Fatalf("after the binding the journal keeps %+v", got)
	}
	if got := approvedModes(t, d, place); !slices.Equal(got, []string{"stream"}) {
		t.Fatalf("after the binding the place is approved for %q, want the stream alone", got)
	}
	d.dieAfter = ""
	d.start()
	waitFor(t, "the place a bound stream after the start", func() bool {
		return strings.Contains(d.mustMount("list"), "\tstream\tbound") && bound(place)
	})
	if !holds(e, docs, "a.txt", "a") {
		t.Error("a.txt is not in Drive as it was")
	}
}
