//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

func addRow(t *testing.T, d *daemon, row folderlist.Row) {
	t.Helper()
	path := filepath.Join(d.cache, "mounts.json")
	asService(t, "the list is in the cache of the service, which a user of its own may change", func() {
		var rows []folderlist.Row
		if data, err := os.ReadFile(path); err == nil {
			if err := json.Unmarshal(data, &rows); err != nil {
				t.Fatal(err)
			}
		}
		data, err := json.Marshal(append(rows, row))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	})
}

func TestOnlyThePlacesRootApprovedAreBound(t *testing.T) {
	setFuseConf(t, "user_allow_other\n")
	e := startEmu(t)
	docs := workDocs(e)
	other := e.Mkdir(e.Root(), "Other")
	d := newDaemon(t, e)
	at := places(t, d)
	addRow(t, d, folderlist.Row{Folder: docs, Target: at + "/old", State: folderlist.Bound})
	d.start()
	d.waitLog("a place of the old list waits for root")
	d.waitLog("not approved by root")
	if bound(at + "/old") {
		t.Fatal("a place of the old list is bound before root approved it")
	}
	d.mustMount("add", "My Drive/Work/Docs", at+"/old")
	waitFor(t, "the place of the old list bound", func() bool { return bound(at + "/old") })
	requireA(t, at+"/old/a.txt")
	d.stop()

	addRow(t, d, folderlist.Row{Folder: other, Target: at + "/sneaked", State: folderlist.Bound})
	d.start()
	waitFor(t, "the place of the old list bound again", func() bool { return bound(at + "/old") })
	d.waitLog("not approved by root")
	if bound(at + "/sneaked") {
		t.Fatal("a row the daemon wrote itself is bound")
	}
	d.logsOnce("not approved by root")

	cmd := rootCmd(context.Background(), daemonBin(t), "mount", "add", "--config",
		filepath.Join(d.dir, "config.toml"), "My Drive/Other", at+"/mine")
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: daemonUID, Gid: daemonGID}}
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "root's") {
		t.Fatalf("mount add as the user of the daemon: %v\n%s", err, out)
	}
	if bound(at + "/mine") {
		t.Fatal("mount add as the user of the daemon bound a folder")
	}
}

func TestTheOldListIsApprovedByNoStart(t *testing.T) {
	setFuseConf(t, "user_allow_other\n")
	e := startEmu(t)
	docs := workDocs(e)
	d := newDaemon(t, e)
	at := places(t, d)
	asService(t, "the list is in the cache of the service, where a cut short write of it stays", func() {
		if err := os.WriteFile(filepath.Join(d.cache, "mounts.json"), []byte("{cut short"), 0o600); err != nil {
			t.Fatal(err)
		}
	})
	d.start()
	d.stop()
	asService(t, "the list is in the cache of the service", func() {
		if err := os.Remove(filepath.Join(d.cache, "mounts.json")); err != nil {
			t.Fatal(err)
		}
	})
	addRow(t, d, folderlist.Row{Folder: docs, Target: at + "/sneaked", State: folderlist.Bound})
	cfg := filepath.Join(d.dir, "config.toml")
	for _, step := range []func(){
		func() {},
		func() {
			asRoot(t, "root's list goes with its folder, as root alone may take it", func() {
				_ = os.RemoveAll(filepath.Join(d.dir, "helper"))
			})
		},
		func() { replaceInFile(t, cfg, "helper/places.json", "helper2/places.json") },
	} {
		step()
		d.start()

		d.waitLog(`msg="bind a folder of the list"`)
		if bound(at + "/sneaked") {
			t.Fatal("a row the daemon wrote itself is bound")
		}
		if out := d.mustMount("list"); !strings.Contains(out, "not approved") {
			t.Fatalf("mount list tells the row otherwise:\n%s", out)
		}
		d.stop()
	}
}

func replaceInFile(t *testing.T, path, old, with string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), old) {
		t.Fatalf("%s holds no %q: %v", path, old, err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, with, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}
