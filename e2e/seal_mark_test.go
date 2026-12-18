//go:build e2e

package e2e

import (
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

func sealedVault(t *testing.T, e *emu) (d *daemon, key string, secret []byte) {
	t.Helper()
	e.Mkdir(e.Root(), "Vault")
	d = newDaemon(t, e)
	key = sealKey(t, d)
	d.start()
	d.mustMount("add", "--seal", "My Drive/Vault", places(t, d)+"/vault")
	secret = []byte("the sealed secret")
	if err := os.WriteFile(d.path("Vault/s.txt"), secret, 0o644); err != nil {
		t.Fatal(err)
	}
	waitSealed(t, e, key, secret, "Vault", "s.txt")
	return d, key, secret
}

func TestAnOpenVersionFromDriveIsSealedAgain(t *testing.T) {
	e := startEmu(t)
	d, key, _ := sealedVault(t, e)
	d.stop()
	second := newDaemon(t, e)
	copyKey(t, key, second)
	second.start()
	f, _ := e.ByPath("Vault", "s.txt")
	edited := []byte("edited in the web interface, open")
	e.Update(f.ID, func(f *driveemulator.File) { f.Content, f.AppProperties = edited, nil })
	waitSealed(t, e, key, edited, "Vault", "s.txt")
	waitOneRevision(t, e, "Vault", "s.txt")
	requireContent(t, second.path("Vault/s.txt"), string(edited))
}

func TestNothingCrossesTheBorderOfASealedFolderByAMove(t *testing.T) {
	e := startEmu(t)
	holder := e.Mkdir(e.Root(), "Holder")
	e.Mkdir(holder, "Inner")
	e.WriteFile(e.Mkdir(e.Root(), "Plain"), "p.txt", []byte("plain"))
	d, key, secret := sealedVault(t, e)
	d.mustMount("add", "--seal", "My Drive/Holder/Inner", places(t, d)+"/inner")
	inner := []byte("sealed in the inner folder")
	if err := os.WriteFile(d.path("Holder/Inner/i.txt"), inner, 0o644); err != nil {
		t.Fatal(err)
	}
	waitSealed(t, e, key, inner, "Holder", "Inner", "i.txt")

	requireBorder(t, d, "with the key", "s.txt")
	copyAcross(t, d.path("Vault/s.txt"), d.path("Plain/s.txt"))
	waitOpen(t, e, secret, "Plain", "s.txt")
	moveMarkedFolder(t, e, d, key, inner)
	if err := os.WriteFile(d.path("Vault/kept.txt"), secret, 0o644); err != nil {
		t.Fatal(err)
	}
	waitSealed(t, e, key, secret, "Vault", "kept.txt")
	d.stop()

	keyless := newDaemon(t, e)
	keyless.start()
	requireBorder(t, keyless, "without the key", "kept.txt")
	if _, err := os.ReadFile(keyless.path("Vault/kept.txt")); !errors.Is(err, syscall.EIO) {
		t.Fatalf("a sealed file read for a copy without the key: %v, want EIO", err)
	}
	for _, path := range [][]string{{"Holder", "Inner", "i.txt"}, {"Vault", "kept.txt"}, {"Plain", "p.txt"}} {
		if _, ok := e.ByPath(path...); !ok {
			t.Fatalf("%s is gone from its place in Drive", strings.Join(path, "/"))
		}
	}
}

func requireBorder(t *testing.T, d *daemon, who, sealed string) {
	t.Helper()
	for from, to := range map[string]string{"Vault/" + sealed: "Plain/" + sealed, "Plain/p.txt": "Vault/p.txt"} {
		if err := os.Rename(d.path(from), d.path(to)); !errors.Is(err, syscall.EXDEV) {
			t.Fatalf("%s: a move of %s to %s: %v, want EXDEV", who, from, to, err)
		}
	}
	if err := os.Rename(d.path("Holder"), d.path("Vault/Holder")); !errors.Is(err, syscall.EACCES) {
		t.Fatalf("%s: a move of a folder with a sealed folder inside into a sealed folder: %v, want EACCES", who, err)
	}
	if st := status(t, d); !strings.Contains(st, "not moved:") || !strings.Contains(st, "Holder/Inner") {
		t.Fatalf("%s: the status does not tell why the folder was not moved:\n%s", who, st)
	}
}

func moveMarkedFolder(t *testing.T, e *emu, d *daemon, key string, inner []byte) {
	t.Helper()
	if err := os.Rename(d.path("Holder/Inner"), d.path("Plain/Inner")); err != nil {
		t.Fatalf("a move of a folder marked to seal: %v", err)
	}
	waitFor(t, "the folder marked to seal moved in Drive", func() bool {
		f, ok := e.ByPath("Plain", "Inner")
		return ok && f.AppProperties["fastgdSealFolder"] == "1"
	})
	waitSealed(t, e, key, inner, "Plain", "Inner", "i.txt")
	if err := os.Rename(d.path("Plain/Inner"), d.path("Holder/Inner")); err != nil {
		t.Fatalf("the move of the folder marked to seal back: %v", err)
	}
	waitFor(t, "the folder marked to seal back in Drive", func() bool {
		_, ok := e.ByPath("Holder", "Inner", "i.txt")
		return ok
	})
}

func TestAFileSealedOutsideTheMarksStaysSealed(t *testing.T) {
	e := startEmu(t)
	e.Mkdir(e.Root(), "Plain")
	e.Mkdir(e.Root(), "Marked")
	d, key, secret := sealedVault(t, e)
	d.mustMount("add", "--seal", "My Drive/Marked", places(t, d)+"/marked")
	left := []byte("left sealed once the mark was gone")
	if err := os.WriteFile(d.path("Marked/m.txt"), left, 0o644); err != nil {
		t.Fatal(err)
	}
	waitSealed(t, e, key, left, "Marked", "m.txt")

	f, _ := e.ByPath("Vault", "s.txt")
	moveInDrive(t, e, f.ID, "Plain")
	marked, _ := e.ByPath("Marked")
	e.Update(marked.ID, func(f *driveemulator.File) { f.AppProperties = nil })
	waitFor(t, "the status to list the files sealed outside", func() bool {
		st := status(t, d)
		return strings.Contains(st, "outside seal:") && strings.Contains(st, "Plain/s.txt") &&
			strings.Contains(st, "Marked/m.txt")
	})

	waitPolls(t, e, 5)
	waitSealed(t, e, key, secret, "Plain", "s.txt")
	waitSealed(t, e, key, left, "Marked", "m.txt")
	waitOneRevision(t, e, "Plain", "s.txt")
	requireContent(t, d.path("Plain/s.txt"), string(secret))
	if err := os.WriteFile(d.path("Plain/s.txt"), []byte("written over"), 0o644); !errors.Is(err, syscall.EACCES) {
		t.Fatalf("a write over a file sealed outside the marks: %v, want EACCES", err)
	}
}

func TestAMachineOnItsOwnAppKeySeesNoMark(t *testing.T) {
	e := startEmu(t)
	e.Mkdir(e.Root(), "Other")
	d, key, _ := sealedVault(t, e)
	d.stop()

	t.Setenv("FASTGD_OWN_APP", "an app key of the owner's own")
	own := newDaemon(t, e)
	copyKey(t, key, own)
	own.start()
	at := places(t, own)
	own.mustMount("add", "My Drive/Vault", at+"/vault")
	if out := own.mustMount("list"); strings.Contains(out, "sealed") {
		t.Fatalf("a machine on its own app key lists the folder as %q", out)
	}
	for _, args := range [][]string{{"seal", at + "/vault"}, {"unseal", at + "/vault"}, {"seal", "--drive"},
		{"add", "--seal", "My Drive/Other", at + "/other"}} {
		out, err := own.mountCmd(args...)
		if err == nil || !strings.Contains(out, "app key of your own") {
			t.Fatalf("mount %s on an app key of one's own answered %q, %v", strings.Join(args, " "), out, err)
		}
	}
	if st := status(t, own); !strings.Contains(st, "seal marks:   not seen") {
		t.Fatalf("the status does not tell that the marks are not seen:\n%s", st)
	}
	if f, ok := e.ByPath("Vault"); !ok || f.AppProperties["fastgdSealFolder"] != "1" {
		t.Fatal("the mark of the folder was changed by a machine that does not see it")
	}
}

func TestNothingIsSealedBeforeTheTreeIsReadAnew(t *testing.T) {
	e := startEmu(t)
	docs := e.Mkdir(e.Root(), "Docs")
	e.Put(driveemulator.File{Name: "TheirDir", MimeType: driveemulator.MimeFolder, Parents: []string{docs},
		OwnedByOther: true})
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	d.mustMount("add", "--seal", "My Drive/Docs", places(t, d)+"/docs")
	d.stop()

	d.inDB(`UPDATE items SET not_mine = 0`, "UPDATE state SET value = 'old' WHERE key = '"+statekeys.Fields.String()+"'")
	e.SetOffline(true)
	d.start()
	for name, content := range map[string]string{"TheirDir/n.txt": "new in their folder", "own.txt": "my own"} {
		if err := os.WriteFile(d.path("Docs/"+name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e.SetOffline(false)
	waitOpen(t, e, []byte("new in their folder"), "Docs", "TheirDir", "n.txt")
	waitSealed(t, e, key, []byte("my own"), "Docs", "own.txt")
	waitOneRevision(t, e, "Docs", "TheirDir", "n.txt")
}
