//go:build e2e

package e2e

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
)

func TestAFileOfAnotherAccountInASealedFolderIsSealed(t *testing.T) {
	e := startEmu(t)
	vault := e.Mkdir(e.Root(), "Vault")
	plain := e.Mkdir(e.Root(), "Plain")
	theirs := e.Put(driveemulator.File{Name: "theirs.txt", Parents: []string{plain}, Content: []byte("theirs, moved in"),
		OwnedByOther: true})
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	d.mustMount("add", "--seal", "My Drive/Vault", places(t, d)+"/vault")
	moveInDrive(t, e, theirs, "Vault")
	waitSealed(t, e, key, []byte("theirs, moved in"), "Vault", "theirs.txt")
	waitOneRevision(t, e, "Vault", "theirs.txt")
	if err := os.WriteFile(d.path("Vault/theirs.txt"), []byte("theirs, written here"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitSealed(t, e, key, []byte("theirs, written here"), "Vault", "theirs.txt")

	e.Put(driveemulator.File{Name: "web.txt", Parents: []string{vault}, Content: []byte("theirs, moved in Drive"),
		OwnedByOther: true})
	waitSealed(t, e, key, []byte("theirs, moved in Drive"), "Vault", "web.txt")
	waitOneRevision(t, e, "Vault", "web.txt")
}

func TestAFileYouMayNotEditStaysOpenInASealedFolder(t *testing.T) {
	e := startEmu(t)
	vault := e.Mkdir(e.Root(), "Vault")
	d := newDaemon(t, e)
	sealKey(t, d)
	d.start()
	d.mustMount("add", "--seal", "My Drive/Vault", places(t, d)+"/vault")
	e.ResetRequests()
	ro := e.Put(driveemulator.File{Name: "ro.txt", Parents: []string{vault}, Content: []byte("read only"),
		OwnedByOther: true, CannotModify: true})
	var st string
	waitFor(t, "the status naming the file", func() bool {
		st = status(t, d)
		return strings.Contains(st, "not sealed:") && strings.Contains(st, "Vault/ro.txt")
	})

	waitPolls(t, e, 5)
	if strings.Contains(status(t, d), "sealing:") {
		t.Fatalf("the seal of the folder does not end:\n%s", status(t, d))
	}
	d.logsOnce("the user may not edit it")
	if lost, _ := filepath.Glob(d.path("/"+drivekinds.LostName+"/My Drive/Vault") + "/ro*"); len(lost) != 0 {
		t.Fatalf("Lost and Found keeps %q", lost)
	}
	for _, r := range e.Requests() {
		if strings.Contains(r.Path, ro) && r.Method != http.MethodGet {
			t.Fatalf("ro.txt, which the user may not edit, went to Drive: %s %s", r.Method, r.Path)
		}
	}
	if f, _ := e.Get(ro); f.AppProperties["fastgdSeal"] != "" || string(f.Content) != "read only" {
		t.Fatal("ro.txt was changed in Drive")
	}
}

func TestAFolderOnItsWayOffItsSealIsWritten(t *testing.T) {
	e := startEmu(t)
	e.Mkdir(e.Root(), "Vault")
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	place := places(t, d) + "/vault"
	d.mustMount("add", "--seal", "My Drive/Vault", place)
	if err := os.WriteFile(d.path("Vault/f0.txt"), []byte("the sealed content"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitSealed(t, e, key, []byte("the sealed content"), "Vault", "f0.txt")

	e.SetUploadPace(10*time.Second, 0)
	d.mustMount("unseal", place)
	for name, content := range map[string]string{"f0.txt": "written off the seal", "new.txt": "new off the seal"} {
		if err := os.WriteFile(d.path("Vault/"+name), []byte(content), 0o644); err != nil {
			t.Fatalf("a write of Vault/%s while the folder goes off its seal: %v", name, err)
		}
	}
	e.SetUploadPace(0, 0)
	waitOpen(t, e, []byte("written off the seal"), "Vault", "f0.txt")
	waitOpen(t, e, []byte("new off the seal"), "Vault", "new.txt")
	waitOneRevision(t, e, "Vault", "f0.txt")
}

func requireOpenAsWas(t *testing.T, e *emu, path ...string) {
	t.Helper()
	if f, ok := e.ByPath(path...); !ok || f.AppProperties["fastgdSeal"] != "" || len(e.Revisions(f.ID)) != 1 {
		t.Fatalf("%s was touched by a refused seal", strings.Join(path, "/"))
	}
}

func TestASealOfAFileYouMayNotEditIsRefused(t *testing.T) {
	e := startEmu(t)
	e.WriteFile(e.Root(), "top.txt", []byte("the content at the top"))
	vault := e.Mkdir(e.Root(), "Vault")
	e.WriteFile(vault, "a.txt", []byte("the content of a"))
	e.Put(driveemulator.File{Name: "ro.txt", Parents: []string{vault}, Content: []byte("read only"),
		OwnedByOther: true, CannotModify: true})
	d := newDaemon(t, e)
	sealKey(t, d)
	d.start()
	place := places(t, d) + "/vault"
	d.mustMount("add", "My Drive/Vault", place)
	for _, args := range [][]string{{"seal", place}, {"seal", "--drive"}} {
		out, err := d.mountCmd(args...)
		if err == nil || !strings.Contains(out, "cannot be sealed") || !strings.Contains(out, "Vault/ro.txt") {
			t.Fatalf("mount %s answered %q, %v", strings.Join(args, " "), out, err)
		}
	}

	waitPolls(t, e, 5)
	for _, path := range [][]string{{"top.txt"}, {"Vault", "a.txt"}, {"Vault", "ro.txt"}} {
		requireOpenAsWas(t, e, path...)
	}
	if st := status(t, d); strings.Contains(st, "sealing:") || strings.Contains(st, "whole of My Drive") {
		t.Fatalf("a refused seal is in the status:\n%s", st)
	}
}

func TestAnUnsealOfAFileYouMayNoLongerEditIsRefused(t *testing.T) {
	e := startEmu(t)
	e.Mkdir(e.Root(), "Vault")
	plain := e.Mkdir(e.Root(), "Plain")
	theirs := e.Put(driveemulator.File{Name: "theirs.txt", Parents: []string{plain}, Content: []byte("theirs"),
		OwnedByOther: true})
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	place := places(t, d) + "/vault"
	d.mustMount("add", "--seal", "My Drive/Vault", place)
	moveInDrive(t, e, theirs, "Vault")
	waitSealed(t, e, key, []byte("theirs"), "Vault", "theirs.txt")
	e.Update(theirs, func(f *driveemulator.File) { f.CannotModify = true })
	waitFor(t, "the right to edit taken off in the mount", func() bool {
		fi, err := os.Stat(d.path("Vault/theirs.txt"))
		return err == nil && fi.Mode()&0o222 == 0
	})
	refused := func(args ...string) {
		t.Helper()
		out, err := d.mountCmd(args...)
		if err == nil || !strings.Contains(out, "cannot be opened") || !strings.Contains(out, "Vault/theirs.txt") {
			t.Fatalf("mount %s answered %q, %v", strings.Join(args, " "), out, err)
		}
	}
	refused("unseal", place)
	if err := os.WriteFile(d.path("Vault/new.txt"), []byte("written after"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitSealed(t, e, key, []byte("written after"), "Vault", "new.txt")
}

func TestAnUnsealOfMyDriveLooksAtTheFilesItOpens(t *testing.T) {
	e := startEmu(t)
	vault := e.Mkdir(e.Root(), "Vault")
	inVault := e.Put(driveemulator.File{Name: "theirs.txt", Parents: []string{vault}, Content: []byte("theirs"),
		OwnedByOther: true})
	top := e.Put(driveemulator.File{Name: "top.txt", Parents: []string{e.Root()}, Content: []byte("top"),
		OwnedByOther: true})
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	place := places(t, d) + "/vault"
	d.mustMount("add", "My Drive/Vault", place)
	d.mustMount("seal", place)
	waitSealed(t, e, key, []byte("theirs"), "Vault", "theirs.txt")
	d.mustMount("seal", "--drive")
	waitSealed(t, e, key, []byte("top"), "top.txt")
	if st := status(t, d); !strings.Contains(st, "the whole of My Drive") {
		t.Fatalf("status does not tell the whole of My Drive sealed:\n%s", st)
	}
	for _, id := range []string{inVault, top} {
		e.Update(id, func(f *driveemulator.File) { f.CannotModify = true })
	}
	waitWritable(t, d, "top.txt", false)
	waitWritable(t, d, "Vault/theirs.txt", false)
	out, err := d.mountCmd("unseal", "--drive")
	if err == nil || !strings.Contains(out, "cannot be opened") || !strings.Contains(out, "top.txt") ||
		strings.Contains(out, "Vault/theirs.txt") {
		t.Fatalf("mount unseal --drive answered %q, %v; want a refusal that names top.txt alone", out, err)
	}
	e.Update(top, func(f *driveemulator.File) { f.CannotModify = false })
	waitWritable(t, d, "top.txt", true)
	d.mustMount("unseal", "--drive")
	waitOpen(t, e, []byte("top"), "top.txt")
	requireVaultStaysSealed(t, e, d)
}

func waitWritable(t *testing.T, d *daemon, path string, writable bool) {
	t.Helper()
	waitFor(t, "the right to edit of "+path+" in the mount", func() bool {
		fi, err := os.Stat(d.path(path))
		return err == nil && (fi.Mode()&0o222 != 0) == writable
	})
}

func requireVaultStaysSealed(t *testing.T, e *emu, d *daemon) {
	t.Helper()
	if st := status(t, d); strings.Contains(st, "the whole of My Drive") {
		t.Fatalf("status tells the whole of My Drive sealed once opened:\n%s", st)
	}
	if f, ok := e.ByPath("Vault", "theirs.txt"); !ok || f.AppProperties["fastgdSeal"] != "age" {
		t.Fatal("the file of the folder marked to seal itself was opened with My Drive")
	}
	if out := d.mustMount("list"); !strings.Contains(out, "sealed") {
		t.Fatalf("the folder marked to seal itself is listed as %q", out)
	}
}
