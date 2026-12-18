//go:build e2e

package e2e

import (
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func waitOneRevision(t *testing.T, e *emu, path ...string) {
	t.Helper()
	waitFor(t, strings.Join(path, "/")+" with one revision", func() bool {
		f, ok := e.ByPath(path...)
		return ok && len(e.Revisions(f.ID)) == 1
	})
}

func TestAFileSealedOverKeepsNoOpenRevision(t *testing.T) {
	e := startEmu(t)
	e.Mkdir(e.Root(), "Vault")
	plain := e.Mkdir(e.Root(), "Plain")
	e.WriteFile(plain, "s.txt", []byte("the plain secret, written before the move"))
	webID := e.WriteFile(plain, "w.txt", []byte("the plain secret, moved in Drive"))
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	d.mustMount("add", "--seal", "My Drive/Vault", places(t, d)+"/vault")
	copyAcross(t, d.path("Plain/s.txt"), d.path("Vault/s.txt"))
	waitSealed(t, e, key, []byte("the plain secret, written before the move"), "Vault", "s.txt")
	waitOneRevision(t, e, "Vault", "s.txt")

	moveInDrive(t, e, webID, "Vault")
	waitSealed(t, e, key, []byte("the plain secret, moved in Drive"), "Vault", "w.txt")
	waitOneRevision(t, e, "Vault", "w.txt")
}

func TestAMachineWithoutTheKeyWritesNothingInASealedFolder(t *testing.T) {
	e := startEmu(t)
	e.Mkdir(e.Root(), "Vault")
	e.WriteFile(e.Mkdir(e.Root(), "Plain"), "p.txt", []byte("plain"))
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	d.mustMount("add", "--seal", "My Drive/Vault", places(t, d)+"/vault")
	secret := []byte("the sealed secret")
	if err := os.WriteFile(d.path("Vault/s.txt"), secret, 0o644); err != nil {
		t.Fatal(err)
	}
	waitSealed(t, e, key, secret, "Vault", "s.txt")
	d.stop()

	other := newDaemon(t, e)
	other.start()
	for _, name := range []string{"from-other.txt", "s.txt"} {
		err := os.WriteFile(other.path("Vault/"+name), []byte("written on the other machine"), 0o644)
		if !errors.Is(err, syscall.EACCES) {
			t.Fatalf("a write of Vault/%s on a machine without the key: %v, want EACCES", name, err)
		}
	}
	if err := os.Rename(other.path("Plain/p.txt"), other.path("Vault/p.txt")); !errors.Is(err, syscall.EXDEV) {
		t.Fatalf("a move of an open file into the sealed folder on a machine without the key: %v, want EXDEV", err)
	}
	if st := status(t, other); !strings.Contains(st, "unsealed:") || !strings.Contains(st, "no key of sealed files") ||
		!strings.Contains(st, "Vault") {
		t.Fatalf("the status does not name the folder:\n%s", st)
	}
	if _, ok := e.ByPath("Vault", "from-other.txt"); ok {
		t.Fatal("a file of the machine without the key reached Drive")
	}
	waitSealed(t, e, key, secret, "Vault", "s.txt")
	other.stop()

	withKey := newDaemon(t, e)
	copyKey(t, key, withKey)
	withKey.start()
	more := []byte("written sealed on the other machine")
	if err := os.WriteFile(withKey.path("Vault/s.txt"), more, 0o644); err != nil {
		t.Fatal(err)
	}
	waitSealed(t, e, key, more, "Vault", "s.txt")
}

func TestAMachineWithoutTheKeyKnowsASealedFolderByItsMark(t *testing.T) {
	e := startEmu(t)
	e.Mkdir(e.Root(), "Empty")
	mixed := e.Mkdir(e.Root(), "Mixed")
	e.Mkdir(mixed, "Deep")
	e.WriteFile(e.Mkdir(e.Root(), "Plain"), "p.txt", []byte("plain"))
	d := newDaemon(t, e)
	sealKey(t, d)
	d.start()
	at := places(t, d)
	d.mustMount("add", "--seal", "My Drive/Empty", at+"/empty")
	d.mustMount("add", "--seal", "My Drive/Mixed", at+"/mixed")
	d.stop()

	open := e.WriteFile(mixed, "open.txt", []byte("put there open"))
	e.Put(driveemulator.File{Name: "doc", Parents: []string{mixed}, MimeType: "application/vnd.google-apps.document"})
	e.Put(driveemulator.File{Name: "link", Parents: []string{mixed},
		MimeType: "application/vnd.google-apps.shortcut", ShortcutTarget: open})

	other := newDaemon(t, e)
	other.start()
	for _, dir := range []string{"Empty", "Mixed", "Mixed/Deep"} {
		if err := os.WriteFile(other.path(dir+"/new.txt"), []byte("other plain"), 0o644); !errors.Is(err,
			syscall.EACCES) {
			t.Fatalf("a new file in %s on a machine without the key: %v, want EACCES", dir, err)
		}
		if err := os.Mkdir(other.path(dir+"/NewDir"), 0o755); !errors.Is(err, syscall.EACCES) {
			t.Fatalf("a new folder in %s on a machine without the key: %v, want EACCES", dir, err)
		}
	}
	if err := os.WriteFile(other.path("Mixed/open.txt"), []byte("written over"), 0o644); !errors.Is(err,
		syscall.EACCES) {
		t.Fatalf("a write over the open file of a sealed folder without the key: %v, want EACCES", err)
	}
	if err := os.WriteFile(other.path("Plain/q.txt"), []byte("q"), 0o644); err != nil {
		t.Fatalf("a new file beside the sealed folders: %v", err)
	}
	waitOpen(t, e, []byte("q"), "Plain", "q.txt")
	if _, ok := e.ByPath("Mixed", "new.txt"); ok {
		t.Fatal("a file of the machine without the key reached the sealed folder in Drive")
	}
}
