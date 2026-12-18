package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/mountcommands"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
)

func TestStatusShowsIgnoredBindingsAlone(t *testing.T) {
	var out bytes.Buffer
	printIgnored(&out, []folderlist.Row{
		{Folder: "a", Target: "/srv/kept", State: folderlist.Bound},
		{Folder: "b", Target: "/srv/waits", State: folderlist.Pending},
		{Folder: "c", Target: "/srv/gone", State: folderlist.Ignored, Reason: filesystem.GoneTrash},
	})
	if want := "binding:      /srv/gone is ignored, its folder is in Drive's trash\n"; out.String() != want {
		t.Fatalf("status prints %q, want %q", out.String(), want)
	}
}

func TestStatusShowsAChangeOfModeNotEnded(t *testing.T) {
	var out bytes.Buffer
	printSwitching(&out, []folderlist.Row{
		{Folder: "a", Target: "/srv/kept", State: folderlist.Bound, Mode: folderlist.Mirror},
		{Folder: "b", Target: "/srv/turns", State: folderlist.Bound, Mode: folderlist.Backup, ToStream: true},
		{Folder: "c", Target: "/srv/empties", State: folderlist.Bound, Mode: folderlist.Mirror, ToStream: true,
			Step: "emptying"},
		{Folder: "d", Target: "/srv/copied", State: folderlist.Bound, Step: "checking"},
	})
	want := "binding:      /srv/turns turns from backup to stream\n" +
		"binding:      /srv/empties turns from mirror to stream: emptying\n" +
		"binding:      /srv/copied changes its mode: checking\n"
	if out.String() != want {
		t.Fatalf("status prints %q, want %q", out.String(), want)
	}
}

func TestMountListShowsTheStepOfAChangeOfMode(t *testing.T) {
	var out bytes.Buffer
	printBindings(&out, []mountcommands.Listed{
		{Row: folderlist.Row{Target: "/srv/kept", State: folderlist.Bound, Mode: folderlist.Mirror}, Path: "A"},
		{Row: folderlist.Row{Target: "/srv/turns", State: folderlist.Bound, Mode: folderlist.Backup, ToStream: true,
			Step: "sending", Sealed: true}, Path: "B"},
		{Row: folderlist.Row{Target: "/srv/copied", State: folderlist.Bound, Step: "checking"}, Path: "C"},
	})
	want := "/srv/kept\t/A\tmirror\tbound\n" +
		"/srv/turns\t/B\tbackup to stream (sending), sealed\tbound\n" +
		"/srv/copied\t/C\tstream (checking)\tbound\n"
	if out.String() != want {
		t.Fatalf("mount list prints %q, want %q", out.String(), want)
	}
}

func TestStatusNamesAListOfBindingsItCannotRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mounts.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	printBindingNotes(&out, dir)
	if got := out.String(); !strings.HasPrefix(got, "bindings:     the list of bindings "+filepath.Join(dir,
		"mounts.json")+" cannot be read") || !strings.Contains(got, "delete the file") {
		t.Fatalf("status prints %q", got)
	}
}
