//go:build e2e && realdrive

package e2e

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveupload"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func TestRealDownloadCopyFollowsAChangeInDrive(t *testing.T) {
	r := testenv.RealDrive(t)
	d := newRealDaemon(t, r, startProxy(t))
	d.start()
	writeIn(t, d, r, "note.txt", []byte("one"))
	inDrive(t, r, "note.txt", sum([]byte("one")))
	var list struct{ Files []struct{ ID string } }
	q := url.Values{"q": {"'" + r.Folder + "' in parents and name = 'note.txt' and trashed = false"},
		"fields": {"files(id)"}}
	if code, body := r.GetJSON("files", q, &list); code != http.StatusOK || len(list.Files) != 1 {
		t.Fatalf("files.list answered %d: %s", code, body)
	}
	place := copyPlace(t, d, nil)
	startCopy(t, d, "My Drive/"+r.FolderName, place)
	note := filepath.Join(place, "note.txt")
	waitFor(t, "the copy of note.txt", func() bool {
		got, err := os.ReadFile(note)
		return err == nil && string(got) == "one"
	})
	if _, err := driveupload.New(r.Drive).UpdateContent(t.Context(), list.Files[0].ID, "text/plain", time.Now(), 3,
		func() io.Reader { return strings.NewReader("two") }); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the change in Drive to reach the copy", func() bool {
		got, err := os.ReadFile(note)
		return err == nil && string(got) == "two"
	})
}

func TestRealBackupReachesDrive(t *testing.T) {
	r := testenv.RealDrive(t)
	d := newRealDaemon(t, r, startProxy(t))
	d.start()
	place := copyPlace(t, d, map[string]string{"one.txt": "one", "sub/two.txt": "two"})
	startBackup(t, d, "My Drive/"+r.FolderName, place)
	inDrive(t, r, "one.txt", sum([]byte("one")))
	writePlace(t, place, "one.txt", "one again")
	inDrive(t, r, "one.txt", sum([]byte("one again")))
}

func TestRealMirrorGoesBothWays(t *testing.T) {
	r := testenv.RealDrive(t)
	d := newRealDaemon(t, r, startProxy(t))
	d.start()
	writeIn(t, d, r, "note.txt", []byte("one"))
	inDrive(t, r, "note.txt", sum([]byte("one")))
	place := copyPlace(t, d, map[string]string{"local.txt": "local"})
	startMirror(t, d, "My Drive/"+r.FolderName, place)
	note := filepath.Join(place, "note.txt")
	waitFor(t, "the mirror of note.txt", func() bool {
		got, err := os.ReadFile(note)
		return err == nil && string(got) == "one"
	})
	inDrive(t, r, "local.txt", sum([]byte("local")))
	writePlace(t, place, "note.txt", "two")
	inDrive(t, r, "note.txt", sum([]byte("two")))
	var list struct{ Files []struct{ ID string } }
	q := url.Values{"q": {"'" + r.Folder + "' in parents and name = 'note.txt' and trashed = false"},
		"fields": {"files(id)"}}
	if code, body := r.GetJSON("files", q, &list); code != http.StatusOK || len(list.Files) != 1 {
		t.Fatalf("files.list answered %d: %s", code, body)
	}
	if _, err := driveupload.New(r.Drive).UpdateContent(t.Context(), list.Files[0].ID, "text/plain", time.Now(), 5,
		func() io.Reader { return strings.NewReader("three") }); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the change in Drive to reach the mirror", func() bool {
		got, err := os.ReadFile(note)
		return err == nil && string(got) == "three"
	})
}
