//go:build e2e

package e2e

import (
	"fmt"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

const (
	twoMachinesSpread = resealSpread
	twoMachinesPoll   = 250 * time.Millisecond
)

func spreadOf(machine, id string, over time.Duration) time.Duration {
	h := fnv.New64a()
	_, _ = h.Write([]byte(machine))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(id))
	return time.Duration(h.Sum64() % uint64(over))
}

func machinesApart(id string, over time.Duration) (early, late string) {
	for i := 0; early == "" || late == ""; i++ {
		m := fmt.Sprintf("machine-%d", i)
		switch s := spreadOf(m, id, over); {
		case early == "" && s <= over/6:
			early = m
		case late == "" && s >= over*5/6:
			late = m
		}
	}
	return early, late
}

func TestTheTwoMachinesThatSealAnewAreFarApart(t *testing.T) {
	const id = "web-version"
	early, late := machinesApart(id, twoMachinesSpread)

	if got := spreadOf("machine", "file", 60*time.Second); got != 3767282540 {
		t.Fatalf("spreadOf gives %d, not what spread of reseal gives", got)
	}
	if gap := spreadOf(late, id, twoMachinesSpread) - spreadOf(early, id, twoMachinesSpread); gap <= 10*twoMachinesPoll {
		t.Fatalf("%s and %s seal anew %s apart, want more than 10 polls", early, late, gap)
	}
}

func setMachine(t *testing.T, d *daemon, machine string) {
	t.Helper()
	asService(t, "the database is in the cache of the service, and the daemon opens it after", func() {
		db, err := database.Open(filepath.Join(d.cache, "meta.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if err := db.SetState(statekeys.Machine, machine); err != nil {
			t.Fatal(err)
		}
	})
}

func TestTwoMachinesSealAWebVersionOnceAtTheirOwnTimes(t *testing.T) {
	e := startEmu(t)
	vault := e.Mkdir(e.Root(), "Vault")
	e.Update(vault, func(f *driveemulator.File) { f.AppProperties = map[string]string{"fastgdSealFolder": "1"} })
	one, other, key := twoMachines(t, e)

	const id = "web-version"
	early, late := machinesApart(id, twoMachinesSpread)
	for d, machine := range map[*daemon]string{one: early, other: late} {
		settled(t, d)
		d.stop()
		setMachine(t, d, machine)
		d.env = append(d.env, "FASTGD_POLL_EVERY="+twoMachinesPoll.String())
		d.start()
		settled(t, d)
	}
	e.ResetRequests()
	secret := []byte("open in a folder marked to seal, as the web interface leaves it")
	put := fast.Now()
	e.Put(driveemulator.File{ID: id, Name: "w.txt", MimeType: "application/octet-stream", Parents: []string{vault},
		Content: secret})
	waitSealed(t, e, key, secret, "Vault", "w.txt")

	fast.Sleep(fast.Until(put.Add(spreadOf(late, id, twoMachinesSpread) + 3*twoMachinesPoll)))
	for _, d := range []*daemon{one, other} {
		settled(t, d)
	}
	n := 0
	for _, r := range e.Requests() {
		if strings.HasPrefix(r.Path, "/upload/") && strings.Contains(r.Path, id) {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("the two machines sent the file %d times, want once", n)
	}
	for _, d := range []*daemon{one, other} {
		if _, err := os.Stat(filepath.Join(d.mnt, drivekinds.LostName)); err == nil {
			t.Fatalf("Lost and Found of %s keeps a copy", d.dir)
		}
	}
}
