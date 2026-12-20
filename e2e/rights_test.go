//go:build e2e

package e2e

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func TestForeignFileRefusesChanges(t *testing.T) {
	e := startEmu(t)
	id := e.Put(driveemulator.File{Name: "theirs.txt", MimeType: "text/plain", Parents: []string{e.Root()},
		Content: []byte("theirs"), CannotModify: true, CannotTrash: true, CannotRename: true})
	d := newDaemon(t, e)
	d.start()

	fi, err := os.Stat(d.path("theirs.txt"))
	if err != nil || fi.Mode().Perm() != 0o400 {
		t.Fatalf("stat: %v, %v", fi, err)
	}
	if got, err := os.ReadFile(d.path("theirs.txt")); err != nil || string(got) != "theirs" {
		t.Fatalf("read: %q, %v", got, err)
	}
	if err := os.WriteFile(d.path("theirs.txt"), []byte("mine"), 0o644); !errors.Is(err, syscall.EACCES) {
		t.Fatalf("a write: %v, want EACCES", err)
	}
	if err := os.Remove(d.path("theirs.txt")); !errors.Is(err, syscall.EACCES) {
		t.Fatalf("rm: %v, want EACCES", err)
	}
	if err := os.Rename(d.path("theirs.txt"), d.path("renamed.txt")); !errors.Is(err, syscall.EACCES) {
		t.Fatalf("mv: %v, want EACCES", err)
	}
	requireRefusedLeftNoTrace(t, e, d, id)
}

func requireRefusedLeftNoTrace(t *testing.T, e *emu, d *daemon, id string) {
	t.Helper()
	if got, err := os.ReadFile(d.path("theirs.txt")); err != nil || string(got) != "theirs" {
		t.Fatalf("after the refused changes the file reads %q, %v", got, err)
	}
	if _, err := os.Stat(d.path("renamed.txt")); !os.IsNotExist(err) {
		t.Fatalf("the refused mv left renamed.txt: %v", err)
	}
	for _, r := range e.Requests() {
		if strings.Contains(r.Path, id) && r.Method != http.MethodGet {
			t.Fatalf("a refused change went to Drive: %s %s", r.Method, r.Path)
		}
	}
}
