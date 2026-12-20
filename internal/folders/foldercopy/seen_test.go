package foldercopy

import (
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

const (
	md5A = "0cc175b9c0f1b6a831c399e269772661"
	md5B = "92eb5ffee6ae2fec3ad71c777531578f"
)

type sumsAt struct {
	StepTaker

	sum     string
	err     error
	inMount map[string]string
}

func (s sumsAt) Sum(string, string, string) (string, error) { return s.sum, s.err }

func (s sumsAt) SumOf(source string) (string, error) {
	if sum, ok := s.inMount[source]; ok {
		return sum, nil
	}
	return "", os.ErrNotExist
}

func TestTheFileOfACopyIsToldByOneRule(t *testing.T) {
	t.Parallel()
	left := seen{Size: 4, Mtime: 1, Ctime: 2, Ino: 3}
	older := kept{seen: seen{Size: 4, Mtime: 1}, MD5: md5A, Content: md5A}
	for name, c := range map[string]struct {
		rec  kept
		e    roothelper.LocalEntry
		sum  string
		err  error
		want bool
	}{
		"as it was left": {kept{seen: left, MD5: md5A, Content: md5A}, roothelper.LocalEntry{Size: 4, Mtime: 1, Ctime: 2,
			Ino: 3}, md5B, nil, true},
		"another size": {kept{seen: left, MD5: md5A, Content: md5A}, roothelper.LocalEntry{Size: 5, Mtime: 1, Ctime: 2,
			Ino: 3}, md5A, nil, false},
		"another time": {kept{seen: left, MD5: md5A, Content: md5A}, roothelper.LocalEntry{Size: 4, Mtime: 9, Ctime: 2,
			Ino: 3}, md5A, nil, false},
		"rights changed": {kept{seen: left, MD5: md5A, Content: md5A}, roothelper.LocalEntry{Size: 4, Mtime: 1, Ctime: 7,
			Ino: 3}, md5A, nil, true},
		"put in its place": {kept{seen: left, MD5: md5A, Content: md5A}, roothelper.LocalEntry{Size: 4, Mtime: 1, Ctime: 7,
			Ino: 8}, md5B, nil, false},
		"cannot be read": {kept{seen: left, MD5: md5A, Content: md5A}, roothelper.LocalEntry{Size: 4, Mtime: 1, Ctime: 7,
			Ino: 8}, md5A, os.ErrPermission, false},
		"no md5 kept": {kept{seen: left, MD5: "2025-01-02"}, roothelper.LocalEntry{Size: 4, Mtime: 1, Ctime: 7,
			Ino: 8}, "", nil, false},
		"older build, same content": {older, roothelper.LocalEntry{Size: 4,
			Mtime: 1, Ctime: 7, Ino: 8}, md5A, nil, true},
		"older build, put in place": {older, roothelper.LocalEntry{Size: 4,
			Mtime: 1, Ctime: 7, Ino: 8}, md5B, nil, false},
		"oldest build, no size": {kept{MD5: md5A, Content: md5A}, roothelper.LocalEntry{Size: 9, Mtime: 9, Ctime: 7,
			Ino: 8}, md5A, nil, true},
	} {
		sum := func() (string, error) { return c.sum, c.err }
		if got := c.rec.leftAt(c.e, c.rec.md5Of(), sum); got != c.want {
			t.Errorf("%s: the file is told as the copy's: %v, want %v", name, got, c.want)
		}
	}
}

func TestACopyOnItsWayToAStreamHoldsWhatItLeft(t *testing.T) {
	t.Parallel()
	left := seen{Size: 4, Mtime: 1, Ctime: 2, Ino: 3}
	for _, mode := range []folderlist.Mode{folderlist.Download, folderlist.Backup, folderlist.Mirror} {
		dir, row := t.TempDir(), folderlist.Row{Mode: mode, Target: "/srv/place"}
		had := map[string]kept{"a.txt": {MD5: md5A, Content: md5A, seen: left, ID: "a"}, "made": {Dir: true, ID: "d"}}
		if err := saveKept(dir, row, had); err != nil {
			t.Fatal(err)
		}
		list := folderlist.Open(dir, "", false, slog.New(slog.DiscardHandler))
		for name, c := range map[string]struct {
			e    roothelper.LocalEntry
			sum  string
			want bool
		}{
			"the file it left": {roothelper.LocalEntry{Rel: "a.txt", Size: 4, Mtime: 1, Ctime: 2, Ino: 3}, md5A, true},

			"a change its record holds": {roothelper.LocalEntry{Rel: "a.txt", Size: 4, Mtime: 1, Ctime: 2, Ino: 3}, md5B,
				false},
			"its file after a chmod": {roothelper.LocalEntry{Rel: "a.txt", Size: 4, Mtime: 1, Ctime: 5, Ino: 3}, md5A, true},
			"a file put in its place": {roothelper.LocalEntry{Rel: "a.txt", Size: 4, Mtime: 1, Ctime: 5, Ino: 9}, md5B,
				false},
			"a file it keeps nothing of": {roothelper.LocalEntry{Rel: "mine.txt", Size: 4, Mtime: 1, Ctime: 2, Ino: 3}, md5A,
				false},
			"a folder it made":      {roothelper.LocalEntry{Rel: "made", Dir: true}, "", true},
			"a folder of the owner": {roothelper.LocalEntry{Rel: "own", Dir: true}, "", mode != folderlist.Download},
		} {
			holds, err := New(list, sumsAt{sum: c.sum}, nil, nil).Holds(row, "/mnt/Docs")
			if err != nil {
				t.Fatal(err)
			}
			if got, sum := holds(c.e); got != c.want || got && !c.e.Dir && sum != md5A {
				t.Errorf("%s: %s is held: %v with %q, want %v", mode, name, got, sum, c.want)
			}
		}
	}
}

func TestTheRecordsOfAFileAModeAreTakenOnce(t *testing.T) {
	t.Parallel()
	left := `"size":4,"mtime":1,"ctime":2,"ino":3`
	for mode, c := range map[folderlist.Mode]struct {
		old  string
		want map[string]kept
	}{
		folderlist.Download: {
			`{"id1":{` + left + `,"from":"a.txt","path":"a (1).txt","version":"v1","readOnly":true},` +
				`"id2":{"from":"d","path":"d"}}`,
			map[string]kept{"a (1).txt": {seen: seen{4, 1, 2, 3}, ID: "id1", Drive: "a.txt", MD5: "v1",
				Content: "v1", ReadOnly: true},
				"d": {ID: "id2"}}},
		folderlist.Backup: {
			`{"a.txt":{` + left + `,"to":"a (1).txt"},"d":{"to":"d","dir":true}}`,
			map[string]kept{"a.txt": {seen: seen{4, 1, 2, 3}, Drive: "a (1).txt"}, "d": {Dir: true}}},
		folderlist.Mirror: {
			`{"a.txt":{` + left + `,"version":"v1"},"d":{"dir":true}}`,
			map[string]kept{"a.txt": {seen: seen{4, 1, 2, 3}, MD5: "v1", Content: "v1"}, "d": {Dir: true}}},
	} {
		dir, row := t.TempDir(), folderlist.Row{Mode: mode, Target: "/srv/place"}
		old := folderlist.FormerStateFile(dir, row.Target, mode)
		if err := os.MkdirAll(filepath.Dir(old), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(old, []byte(c.old), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := loadKept(dir, row, false)
		if err != nil || !maps.Equal(got, c.want) {
			t.Fatalf("%s: the records of the old file are %+v: %v, want %+v", mode, got, err, c.want)
		}
		if err := saveKept(dir, row, got); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(old); !os.IsNotExist(err) {
			t.Errorf("%s: the old file is still there: %v", mode, err)
		}
		if again, err := loadKept(dir, row, false); err != nil || !maps.Equal(again, c.want) {
			t.Errorf("%s: the state written is read as %+v: %v", mode, again, err)
		}
	}
}
