package foldercopy

import (
	"log/slog"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

func TestADownloadTakesAnItemWhereItKeepsIt(t *testing.T) {
	t.Parallel()
	list := folderlist.Open(t.TempDir(), "", false, slog.New(slog.DiscardHandler))
	p := &pass{m: New(list, nil, nil, nil), row: folderlist.Row{Mode: folderlist.Download, Target: "/srv/place"},
		had: map[string]kept{"b (1).txt": {ID: "y", Drive: "b.txt"}, "old.txt": {ID: "m"}, "gone.txt": {ID: "g"}},
		tree: []folderlist.CopyEntry{{Path: "b (1).txt", ID: "z"}, {Path: "b.txt", ID: "y"},
			{Path: "moved.txt", ID: "m"}, {Path: "new.txt", ID: "n"}}}
	got := map[string]string{}
	for _, it := range p.items() {
		got[it.d.ID] = it.path
	}
	want := map[string]string{"y": "b (1).txt", "m": "old.txt", "n": "new.txt"}
	if len(got) != len(want) || got["y"] != want["y"] || got["m"] != want["m"] || got["n"] != want["n"] {
		t.Errorf("the items of Drive are taken at %v, want %v", got, want)
	}
	if !p.failed {
		t.Error("an item whose path holds the copy of another does not fail the pass")
	}
}
