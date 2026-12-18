package modeswitch

import (
	"bytes"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/foldercopy"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type noMounts struct{}

func (noMounts) IsOurs(string) bool { return false }

type unreadMount struct {
	foldercopy.Mount

	err error
}

func (m unreadMount) Folder(id string) (folderlist.Folder, error) {
	return folderlist.Folder{Path: id, Ino: 2}, m.err
}

type unlisted struct{ foldercopy.StepTaker }

func (unlisted) List(string, string) ([]roothelper.LocalEntry, error) {
	return nil, errors.New("the helper does not answer")
}

func TestAPlaceThatCannotBeListedIsToldAndNotEmptied(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var log bytes.Buffer
	l := folderlist.Open(dir, filepath.Join(dir, "mnt"), true, slog.New(slog.NewTextHandler(&log, nil)))
	m := New(l, foldercopy.New(l, unlisted{}, nil, nil), NewBinding(l, nil, noMounts{}), actionqueue.New(), nil, nil)
	r := folderlist.Row{Target: filepath.Join(dir, "a"), Folder: "f", Mode: folderlist.Mirror, ToStream: true}
	for what, folders := range map[string]unreadMount{"read the folder": {err: errors.New("closed")},
		"list the place": {}} {
		if _, listed := m.leftAt(folders, r); listed || !strings.Contains(log.String(), what) {
			t.Errorf("%s fails: listed %v, log:\n%s", what, listed, log.String())
		}
	}
}
