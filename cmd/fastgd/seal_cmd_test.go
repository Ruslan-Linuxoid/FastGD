package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/daemon"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/mountcommands"
)

func TestMountAskTakesItsArgumentsAndAnAbsolutePlace(t *testing.T) {
	t.Chdir(t.TempDir())
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	place := filepath.Join(here, "docs")
	for _, c := range []struct {
		op   string
		rest []string
		want mountcommands.Ask
	}{
		{mountcommands.OpAdd, []string{"My Drive/Docs", "docs"},
			mountcommands.Ask{Op: mountcommands.OpAdd, Path: "My Drive/Docs", Target: place}},
		{mountcommands.OpRemove, []string{"docs"}, mountcommands.Ask{Op: mountcommands.OpRemove, Target: place}},
		{mountcommands.OpSeal, []string{"docs"}, mountcommands.Ask{Op: mountcommands.OpSeal, Target: place}},
		{mountcommands.OpUnseal, []string{"docs"}, mountcommands.Ask{Op: mountcommands.OpUnseal, Target: place}},
		{mountcommands.OpMode, []string{"docs", "backup"},
			mountcommands.Ask{Op: mountcommands.OpMode, Target: place, Mode: "backup"}},
		{mountcommands.OpList, nil, mountcommands.Ask{Op: mountcommands.OpList}},
	} {
		if got, err := mountAskOf(c.op, c.rest); err != nil || got != c.want {
			t.Errorf("mount %s %q asks %+v, %v; want %+v", c.op, c.rest, got, err, c.want)
		}
	}
	for op, rest := range map[string][]string{mountcommands.OpAdd: {"docs"}, mountcommands.OpRemove: nil,
		mountcommands.OpMode: {"docs"}, mountcommands.OpList: {"docs"}, "move": {"docs"}} {
		if _, err := mountAskOf(op, rest); err == nil || err.Error() != mountUsage {
			t.Errorf("mount %s %q answered %v, want the usage", op, rest, err)
		}
	}
}

type giver struct {
	err error
	got *string
}

func (g giver) GiveKey(text string) error {
	*g.got = text
	return g.err
}

func TestASealKeyIsMadeOnce(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "seal.key")
	var out bytes.Buffer
	if err := writeSealKey(path, giver{err: mountcommands.ErrNotRunning, got: new(string)}, &out); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(path)
	if err != nil || !strings.Contains(out.String(), "the key of sealed files is in "+path) ||
		!strings.Contains(out.String(), "the daemon is not running") {
		t.Fatalf("the key: %v; told %q", err, out.String())
	}
	if err := writeSealKey(path, giver{got: new(string)}, &bytes.Buffer{}); err == nil {
		t.Fatal("a second key is made over the first")
	}
	if again, err := os.ReadFile(path); err != nil || !bytes.Equal(again, first) {
		t.Fatalf("the first key changed: %v", err)
	}
}

func TestTheRunningDaemonIsGivenTheKey(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "seal.key")
	var out bytes.Buffer
	got := new(string)
	if err := writeSealKey(path, giver{got: got}, &out); err != nil {
		t.Fatal(err)
	}
	file, err := os.ReadFile(path)
	if err != nil || *got == "" || !strings.Contains(string(file), *got) ||
		!strings.Contains(out.String(), "the running daemon took the key") {
		t.Fatalf("the daemon got %d bytes of the key; told %q; %v", len(*got), out.String(), err)
	}
	other := filepath.Join(t.TempDir(), "seal.key")
	err = writeSealKey(other, giver{err: mountcommands.ErrKeyThere, got: new(string)}, &bytes.Buffer{})
	if _, statErr := os.Stat(other); err == nil || !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("a daemon with a key: %v; the new file: %v", err, statErr)
	}
}

func TestStatusNamesABoundedCountOfFilesSealedOutside(t *testing.T) {
	t.Parallel()
	names := make([]string, namedSealedOutside+1)
	for i := range names {
		names[i] = fmt.Sprintf("f%02d.txt", i)
	}
	for n, want := range map[int]string{
		1: "outside seal: 1 files", namedSealedOutside + 1: fmt.Sprintf("more than %d files", namedSealedOutside),
	} {
		var b bytes.Buffer
		printSealMarks(&b, daemon.Status{SealedOutside: names[:n]}, false)
		out := b.String()
		if !strings.Contains(out, want) || strings.Contains(out, names[namedSealedOutside]) {
			t.Errorf("with %d sealed outside status says %q", n, out)
		}
	}
}

func TestStatusTellsTheStateOfTheSeals(t *testing.T) {
	t.Parallel()
	var b bytes.Buffer
	printSealMarks(&b, daemon.Status{DriveSealed: true, SealUnmarked: time.Now(), UnmarkedPath: "Docs/a.txt"}, true)
	for _, want := range []string{"seal marks:   not seen", "sealed:       the whole of My Drive",
		"unsealed:     a write was refused", "Docs/a.txt"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("status lacks %q:\n%s", want, b.String())
		}
	}
	b.Reset()
	printSealMarks(&b, daemon.Status{}, false)
	if b.Len() != 0 {
		t.Errorf("status with no seals tells %q", b.String())
	}
}
