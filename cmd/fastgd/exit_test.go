package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/daemon"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/mountcommands"
)

const noConfig = "/nonexistent/fastgd.toml"

func TestTheExitCodeOfEveryCommandLine(t *testing.T) {
	for _, c := range []struct {
		cmd  string
		args []string
		code int
	}{
		{"status", []string{"-h"}, 0},
		{"mount", []string{"list", "-h"}, 0},
		{"auth", []string{"-h"}, 0},
		{"status", []string{"-nosuch"}, exitUsage},
		{"sync", []string{"-config", noConfig, "extra"}, exitUsage},
		{"status", []string{"-config", noConfig, "/etc/other.toml"}, exitUsage},
		{"seal-key", []string{"-config", noConfig, "extra"}, exitUsage},
		{"run", []string{"-config", noConfig, "extra"}, exitUsage},
		{"mount", nil, exitUsage},
		{"mount", []string{"move", "-config", noConfig}, exitUsage},
		{"mount", []string{"add", "-config", noConfig, "Docs"}, exitUsage},
		{"mount", []string{"seal", "-config", noConfig, "--drive", "/srv"}, exitUsage},
		{"mount", []string{"add", "-nosuch"}, exitUsage},
		{"auth", []string{"-config", noConfig, "extra"}, exitUsage},
		{"auth", []string{"-token", "t.json", "extra"}, exitUsage},
		{"status", []string{"-config", noConfig}, 1},
	} {
		var w bytes.Buffer
		err := commands()[c.cmd].run(c.args)
		if got := exitCode(c.cmd, err, &w); got != c.code {
			t.Errorf("fastgd %s %q exits %d (%v), want %d", c.cmd, c.args, got, err, c.code)
		}
		var u usageError
		if errors.As(err, &u) && u.told && w.Len() != 0 {
			t.Errorf("fastgd %s %q prints the error of its flags again: %q", c.cmd, c.args, w.String())
		}
	}
}

func TestAFailingOperationDueAtOnceIsDueNow(t *testing.T) {
	var b bytes.Buffer
	printFailingOps(&b, daemon.Status{Failing: []daemon.Failing{{Attempts: 2, LastError: "503", Path: "Docs/a.txt"}}})
	if out := b.String(); !strings.Contains(out, "attempt 2, next now: 503") || strings.Contains(out, "1970") {
		t.Errorf("status prints %q", out)
	}
	b.Reset()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local)
	printFailingOps(&b, daemon.Status{Failing: []daemon.Failing{{Attempts: 2, NextTry: at, Path: "Docs/a.txt"}}})
	if out := b.String(); !strings.Contains(out, "next at 2026-01-02 03:04:05") {
		t.Errorf("status prints %q", out)
	}
}

func TestTheTextsOfABindingArePlain(t *testing.T) {
	var b bytes.Buffer
	printIgnored(&b, []folderlist.Row{{Target: "/srv/a", State: folderlist.Ignored, Reason: "gone \x1b[2J\u202ex"}})
	printBindings(&b, []mountcommands.Listed{{Path: "Docs", Row: folderlist.Row{Target: "/srv/b",
		State: mountcommands.Ignored, Reason: "bad \x1b]0;t\a", Step: "s\u202e"}}})
	if out := b.String(); strings.ContainsAny(out, "\x1b\a\u202e") {
		t.Errorf("the bindings print %q", out)
	}
}
