package foldercopy

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

func TestACutPassKeepsTheRecordsOfThePathsItDidNotTake(t *testing.T) {
	t.Parallel()
	list := folderlist.Open(t.TempDir(), "", false, slog.New(slog.DiscardHandler))
	had := map[string]kept{"a.txt": {ID: "a", MD5: "v"}, "b.txt": {ID: "b", MD5: "v"}, "c.txt": {ID: "c", MD5: "v"}}
	tree := make([]folderlist.CopyEntry, 0, len(had))
	for path, rec := range had {
		tree = append(tree, folderlist.CopyEntry{Path: path, ID: rec.ID, Version: rec.MD5})
	}
	p := &pass{m: New(list, nil, nil, nil), row: folderlist.Row{Mode: folderlist.Download, Target: "/srv/place"},
		had: had, now: map[string]kept{}, tree: tree}
	p.takeAll(p.items(), func() error { return errors.New("the ctx ended") })
	if !p.cut || len(p.now) != len(had) {
		t.Fatalf("a pass cut %v keeps %v, want the %d records it had", p.cut, p.now, len(had))
	}
}

func TestAMirrorKeepsAFolderItLeavesForLaterUntilItIsGone(t *testing.T) {
	t.Parallel()
	list := folderlist.Open(t.TempDir(), "", false, slog.New(slog.DiscardHandler))
	row := folderlist.Row{Mode: folderlist.Mirror, Target: "/srv/place"}
	for name, drive := range map[string]map[string]folderlist.CopyEntry{
		"gone from the place": {"d": {Path: "d", Dir: true}},
		"gone from both":      nil,
	} {
		p := &pass{m: New(list, nil, nil, nil), row: row, had: map[string]kept{"d": {Dir: true}}, now: map[string]kept{},
			drive: drive}
		items := p.items()
		p.takeAll(items, func() error { return nil })
		if _, ok := p.now["d"]; !ok {
			t.Errorf("%s: the folder left for later is kept no more", name)
		}
		if drive != nil {
			continue
		}
		p.cut = false
		p.takeGoneDirs(items, func() error { return nil })
		if _, ok := p.now["d"]; ok {
			t.Errorf("%s: the folder is still kept", name)
		}
	}
}
