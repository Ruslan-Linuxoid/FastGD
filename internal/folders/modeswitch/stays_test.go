package modeswitch

import (
	"errors"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/foldercopy"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type brokenJournal struct{}

var errJournal = errors.New("the journal is not written")

func (brokenJournal) SwitchStep(string, string) error { return errJournal }

func (brokenJournal) SwitchDone(string, folderlist.Mode) error { return nil }

func (brokenJournal) Switches() ([]rootfiles.Switch, error) { return nil, nil }

type askedBinder struct{ asked []string }

func (b *askedBinder) Bind(_, target string) error {
	b.asked = append(b.asked, "bind "+target)
	return nil
}

func (b *askedBinder) BindOver(_, target string) error {
	b.asked = append(b.asked, "bind over "+target)
	return nil
}

func (b *askedBinder) Unbind(target string) error {
	b.asked = append(b.asked, "unbind "+target)
	return nil
}

type everyPlace struct{}

func (everyPlace) IsOurs(string) bool { return true }

func TestAStreamWhoseUnbindingIsNotNotedIsNotBoundAgain(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := folderlist.Open(dir, filepath.Join(dir, "mnt"), true, slog.New(slog.DiscardHandler))
	r := folderlist.Row{Folder: "f", Target: filepath.Join(dir, "a"), State: folderlist.Bound}
	l.Lock()
	err := l.Append(r)
	l.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	b := &askedBinder{}
	m := New(l, foldercopy.New(l, nil, nil, nil), NewBinding(l, b, everyPlace{}), actionqueue.New(), brokenJournal{}, nil)
	if err := m.streamToCopy(r, folderlist.Mirror); !errors.Is(err, errJournal) {
		t.Fatalf("the change gave %v", err)
	}
	if len(b.asked) != 0 {
		t.Errorf("the helper was asked %q", b.asked)
	}
	if rows := l.RowsNow(); len(rows) != 1 || rows[0].Mode != folderlist.Stream || rows[0].Step != "" {
		t.Errorf("the list holds %+v, want the stream as it was", rows)
	}
}
