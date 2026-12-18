package filetree

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func openTest(tb testing.TB) Tree {
	tb.Helper()
	s, err := database.Open(filepath.Join(tb.TempDir(), "meta.db"))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { s.Close() })
	return New(s)
}

func mustPut(tb testing.TB, s Tree, items ...stored.Item) {
	tb.Helper()
	if err := s.s.PutItems(items); err != nil {
		tb.Fatal(err)
	}
}

func setRoot(tb testing.TB, s Tree) {
	tb.Helper()
	if err := s.s.SetState(statekeys.RootID, "root"); err != nil {
		tb.Fatal(err)
	}
	if err := s.s.SetTop("root", time.Unix(0, 0)); err != nil {
		tb.Fatal(err)
	}
}

func dir(id, parent, name string) stored.Item {
	return stored.Item{ID: id, Kind: drivekinds.KindDir, Mime: "application/vnd.google-apps.folder", Name: name,
		Parent: parent}
}

func file(id, parent, name string) stored.Item {
	return stored.Item{ID: id, Kind: drivekinds.KindFile, Mime: "text/plain", Name: name, Parent: parent}
}

func shortcut(id, parent, name, target string) stored.Item {
	return stored.Item{ID: id, Kind: drivekinds.KindShortcut, Mime: "application/vnd.google-apps.shortcut", Name: name,
		Parent: parent, ShortcutTarget: target}
}
