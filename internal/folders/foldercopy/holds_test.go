package foldercopy

import (
	"crypto/md5"
	"encoding/hex"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

func TestAFileOfARecordOfNoMD5IsToldByTheFileOfTheMount(t *testing.T) {
	t.Parallel()
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("link"), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := md5.Sum([]byte("link"))
	inMount := hex.EncodeToString(sum[:])
	e := roothelper.LocalEntry{Rel: "a.txt", Size: 4, Mtime: 1, Ctime: 2, Ino: 3}
	for _, mode := range []folderlist.Mode{folderlist.Download, folderlist.Backup, folderlist.Mirror} {
		dir, row := t.TempDir(), folderlist.Row{Mode: mode, Target: "/srv/place"}
		rec := kept{MD5: "2025-01-02", seen: seenOf(e), ID: "a"}
		if err := saveKept(dir, row, map[string]kept{"a.txt": rec}); err != nil {
			t.Fatal(err)
		}
		list := folderlist.Open(dir, "", false, slog.New(slog.DiscardHandler))
		for at, want := range map[string]bool{inMount: true, md5B: false} {
			holds, err := New(list, sumsAt{sum: at}, nil, nil).Holds(row, src)
			if err != nil {
				t.Fatal(err)
			}
			if got, told := holds(e); got != want || got && told != inMount {
				t.Errorf("%s: the file of %s at the place is held: %v with %q, want %v", mode, at, got, told, want)
			}
		}
	}
}

func TestTheFileOfTheMountTellsAllOfItsContent(t *testing.T) {
	t.Parallel()
	content := make([]byte, roothelper.CompareUpTo+1)
	path := filepath.Join(t.TempDir(), "big")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := md5.Sum(content)
	if got, err := fileSum(path); err != nil || got != hex.EncodeToString(sum[:]) {
		t.Errorf("the file of the mount sums to %q, %v; want the md5 of all of it", got, err)
	}
}

func TestAChangedFileOfNoMD5IsNotReadThroughTheMount(t *testing.T) {
	t.Parallel()
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("link"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir, row := t.TempDir(), folderlist.Row{Mode: folderlist.Mirror, Target: "/srv/place"}
	left := roothelper.LocalEntry{Rel: "a.txt", Size: 4, Mtime: 1, Ctime: 2, Ino: 3}
	if err := saveKept(dir, row, map[string]kept{"a.txt": {seen: seenOf(left)}}); err != nil {
		t.Fatal(err)
	}
	holds, err := New(folderlist.Open(dir, "", false, slog.New(slog.DiscardHandler)), sumsAt{sum: md5A}, nil, nil).
		Holds(row, src)
	if err != nil {
		t.Fatal(err)
	}
	changed := left
	changed.Size, changed.Mtime = 9, 5

	if held, read := holds(changed); held || read != "" {
		t.Errorf("the changed file is held: %v, its file in the mount read as %q; want neither", held, read)
	}
}

func TestAnEncryptedDownloadTakesItsFilesOffOnItsWayToAStream(t *testing.T) {
	t.Parallel()
	list := folderlist.Open(t.TempDir(), "", false, slog.New(slog.DiscardHandler))
	row := folderlist.Row{Mode: folderlist.Download, Target: "/srv/place", State: folderlist.Bound}
	if err := list.Append(row); err != nil {
		t.Fatal(err)
	}
	at := roothelper.LocalEntry{Rel: "s.txt", Size: 4, Mtime: 1, Ctime: 2, Ino: 3}
	steps := placedThenChanged{left: at, now: at, md5: md5A}
	d := folderlist.CopyEntry{Path: "s.txt", ID: "s", MD5: md5A, Version: md5B, Size: 4, Mtime: time.Unix(0, 1)}
	p := &pass{ctx: t.Context(), m: New(list, steps, nil, nil), row: row, had: map[string]kept{}, now: map[string]kept{},
		tree: []folderlist.CopyEntry{d}, drive: map[string]folderlist.CopyEntry{d.Path: d},
		local: map[string]roothelper.LocalEntry{}}
	p.run(func() error { return nil })
	holds, err := New(list, steps, nil, nil).Holds(row, "/mnt/Docs")
	if err != nil {
		t.Fatal(err)
	}
	if held, sum := holds(at); !held || sum != md5A {
		t.Errorf("the file the download put is held: %v with %q, want true with the md5 of its content", held, sum)
	}
}
