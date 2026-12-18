//go:build e2e

package e2e

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func requireUntouched(t *testing.T, e *emu, id, what string, content []byte) {
	t.Helper()
	f, _ := e.Get(id)
	if f.AppProperties["fastgdSeal"] != "" || !bytes.Equal(f.Content, content) {
		t.Fatalf("%s was sealed with the whole of My Drive", what)
	}
}

func TestTheWholeOfMyDriveIsSealedAndOpened(t *testing.T) {
	e := startEmu(t)
	e.WriteFile(e.Root(), "top.txt", []byte("the content at the top of My Drive"))
	docs := e.Mkdir(e.Root(), "Docs")
	e.WriteFile(docs, "a.txt", []byte("the content of a in Docs"))
	e.Put(driveemulator.File{Name: "theirs.txt", Parents: []string{docs}, Content: []byte("the content of theirs"),
		OwnedByOther: true})
	shared := e.Put(driveemulator.File{Name: "s.txt", Content: []byte("the content shared with me"), SharedWithMe: true})
	onTeam := e.WriteFile(e.AddSharedDrive("Team"), "t.txt", []byte("the content on the shared drive"))
	doc := e.WriteGoogleFile(e.Root(), "Report", "application/vnd.google-apps.document")
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	place := places(t, d) + "/docs"
	d.mustMount("add", "My Drive/Docs", place)

	if out := d.mustMount("seal", "--drive"); !strings.Contains(out, "sealed My Drive") {
		t.Fatalf("mount seal --drive answered %q", out)
	}
	if st := status(t, d); !strings.Contains(st, "sealed:       the whole of My Drive") {
		t.Fatalf("status does not tell that the whole of My Drive is sealed:\n%s", st)
	}
	written := []byte("the content written on the shared drive")
	if err := os.WriteFile(d.path("/Shared drives/Team/t.txt"), written, 0o644); err != nil {
		t.Fatal(err)
	}
	waitSealed(t, e, key, []byte("the content at the top of My Drive"), "top.txt")
	waitSealed(t, e, key, []byte("the content of a in Docs"), "Docs", "a.txt")
	waitSealed(t, e, key, []byte("the content of theirs"), "Docs", "theirs.txt")
	waitFor(t, "the file written on the shared drive in Drive", func() bool {
		f, _ := e.Get(onTeam)
		return bytes.Equal(f.Content, written)
	})
	requireUntouched(t, e, onTeam, "the file of the shared drive", written)
	requireUntouched(t, e, shared, "the file shared with me", []byte("the content shared with me"))
	if f, _ := e.Get(doc); f.AppProperties["fastgdSeal"] != "" {
		t.Fatal("the Google Doc was sealed with the whole of My Drive")
	}
	if out, err := d.mountCmd("unseal", place); err == nil || !strings.Contains(out, "whole of My Drive") {
		t.Fatalf("mount unseal of a binding of a sealed My Drive answered %q, %v", out, err)
	}

	d.mustMount("unseal", "--drive")
	if st := status(t, d); strings.Contains(st, "the whole of My Drive") {
		t.Fatalf("status tells the whole of My Drive sealed once opened:\n%s", st)
	}
	waitOpen(t, e, []byte("the content at the top of My Drive"), "top.txt")
	waitOpen(t, e, []byte("the content of a in Docs"), "Docs", "a.txt")
	waitOpen(t, e, []byte("the content of theirs"), "Docs", "theirs.txt")
}

func TestASealedMyDriveStaysSealedOverARestart(t *testing.T) {
	e := startEmu(t)
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	d.mustMount("seal", "--drive")
	d.stop()
	d.start()
	if err := os.WriteFile(d.path("new.txt"), []byte("the content written after the restart"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitSealed(t, e, key, []byte("the content written after the restart"), "new.txt")
}

func TestASealedMyDriveLeavesWhatIsSharedWithMe(t *testing.T) {
	e := startEmu(t)
	docs := e.Mkdir(e.Root(), "Docs")
	e.Put(driveemulator.File{Name: "theirs.txt", Parents: []string{docs}, Content: []byte("theirs in Docs"),
		OwnedByOther: true})
	s2 := e.Put(driveemulator.File{Name: "s2.txt", Parents: []string{docs}, Content: []byte("shared, put in Docs"),
		OwnedByOther: true, SharedWithMe: true})
	sharedF := e.Put(driveemulator.File{Name: "SharedF", MimeType: driveemulator.MimeFolder, Parents: []string{e.Root()},
		OwnedByOther: true, SharedWithMe: true})
	in := e.Put(driveemulator.File{Name: "in.txt", Parents: []string{sharedF}, Content: []byte("in the shared folder"),
		OwnedByOther: true})
	theirDir := e.Put(driveemulator.File{Name: "TheirDir", MimeType: driveemulator.MimeFolder, Parents: []string{docs},
		OwnedByOther: true})
	inTheirs := e.Put(driveemulator.File{Name: "t.txt", Parents: []string{theirDir}, Content: []byte("in their folder"),
		OwnedByOther: true})
	sub := e.Put(driveemulator.File{Name: "sub", MimeType: driveemulator.MimeFolder, Parents: []string{sharedF},
		OwnedByOther: true})
	deep := e.Put(driveemulator.File{Name: "deep.txt", Parents: []string{sub}, Content: []byte("deep in it"),
		OwnedByOther: true})
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	d.mustMount("seal", "--drive")
	written := []byte("written in the shared folder")
	if err := os.WriteFile(d.path("/Shared with me/SharedF/new.txt"), written, 0o644); err != nil {
		t.Fatal(err)
	}
	waitSealed(t, e, key, []byte("theirs in Docs"), "Docs", "theirs.txt")
	waitFor(t, "the end of the seal", func() bool { return !strings.Contains(status(t, d), "sealing:") })
	var created driveemulator.File
	waitFor(t, "new.txt in Drive", func() bool {
		var ok bool
		created, ok = e.ByPath("SharedF", "new.txt")
		return ok && bytes.Equal(created.Content, written)
	})
	requireUntouched(t, e, created.ID, "the file written in the shared folder", written)
	requireUntouched(t, e, s2, "the file of Shared with me put in Docs", []byte("shared, put in Docs"))
	requireUntouched(t, e, in, "the file of the shared folder", []byte("in the shared folder"))
	requireUntouched(t, e, deep, "the file deep in the shared folder", []byte("deep in it"))
	requireUntouched(t, e, inTheirs, "the file of a folder of another account in Docs", []byte("in their folder"))
	if out, err := d.mountCmd("add", "--seal", "My Drive/Docs/TheirDir", places(t, d)+"/their"); err == nil ||
		!strings.Contains(out, "folder of another user") {
		t.Fatalf("a folder in the one of another account was marked to seal: %q", out)
	}
	d.stop()

	other := newDaemon(t, e)
	other.start()
	fromOther := []byte("from the other machine")
	if err := os.WriteFile(other.path("SharedF/sub/other.txt"), fromOther, 0o644); err != nil {
		t.Fatalf("a write in the shared folder on a machine without the mark: %v", err)
	}
	waitFor(t, "other.txt in Drive", func() bool {
		f, ok := e.ByPath("SharedF", "sub", "other.txt")
		return ok && bytes.Equal(f.Content, fromOther) && f.AppProperties["fastgdSeal"] == ""
	})
}
