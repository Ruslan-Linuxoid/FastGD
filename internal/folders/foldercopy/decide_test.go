package foldercopy

import (
	"errors"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

var (
	leftSeen = seen{Size: 4, Mtime: 1, Ctime: 2, Ino: 3}
	asLeft   = &roothelper.LocalEntry{Rel: "a.txt", Size: 4, Mtime: 1, Ctime: 2, Ino: 3}
	chmodded = &roothelper.LocalEntry{Rel: "a.txt", Size: 4, Mtime: 1, Ctime: 7, Ino: 3}
	edited   = &roothelper.LocalEntry{Rel: "a.txt", Size: 9, Mtime: 5, Ctime: 7, Ino: 3}
	inDrive  = &folderlist.CopyEntry{Path: "a.txt", ID: "a", Version: md5A, MD5: md5A, Mtime: time.Unix(0, 1)}
	onItsWay = &folderlist.CopyEntry{Path: "a.txt", ID: "a", Version: md5A, MD5: md5A, Ahead: true}
	putHere  = &folderlist.CopyEntry{Path: "a.txt", ID: "a", Version: "12", MD5: md5B, Mtime: time.Unix(0, 1)}
	newer    = &folderlist.CopyEntry{Path: "a.txt", ID: "a", Version: md5B, MD5: md5B, Mtime: time.Unix(0, 1)}
)

type pair struct {
	d        *folderlist.CopyEntry
	l        *roothelper.LocalEntry
	rec      *kept
	sum      string
	toStream bool
}

type fixedSum string

func (f fixedSum) md5() (string, error) {
	if f == "" {
		return "", errors.New("the file cannot be read")
	}
	return string(f), nil
}

func (p pair) item() item {
	it := item{path: "a.txt", d: p.d, l: p.l, toStream: p.toStream}
	if p.rec != nil {
		it.rec, it.agreed = *p.rec, true
	}
	if p.l != nil {
		it.file = fixedSum(p.sum)
	}
	return it
}

func requireDecisions(t *testing.T, decide func(item) action, table map[string]struct {
	p    pair
	want action
}) {
	t.Helper()
	for name, c := range table {
		got := decide(c.p.item())
		if c.want.rec == (kept{}) {
			got.rec = kept{}
		}
		got.err = nil
		if got != c.want {
			t.Errorf("%s: the mode decides %+v, want %+v", name, got, c.want)
		}
	}
}

func TestWhatADownloadDecides(t *testing.T) {
	t.Parallel()
	numbered := &kept{ID: "a", Drive: "a.txt", MD5: md5A, Content: md5A}
	moved := &folderlist.CopyEntry{Path: "b.txt", ID: "a", Version: md5A}
	locked := &folderlist.CopyEntry{Path: "a.txt", ID: "a", Version: md5A, ReadOnly: true}
	dir := &folderlist.CopyEntry{Path: "d", ID: "d", Dir: true}
	requireDecisions(t, decideDownload, map[string]struct {
		p    pair
		want action
	}{
		"new in Drive":     {pair{d: inDrive}, action{do: toPlace, rel: "a.txt", replace: true}},
		"as copied":        {pair{d: inDrive, rec: &kept{ID: "a", MD5: md5A, Content: md5A}}, action{do: keep}},
		"changed in Drive": {pair{d: newer, rec: numbered}, action{do: toPlace, rel: "a.txt", replace: true}},
		"moved in Drive":   {pair{d: moved, rec: numbered}, action{do: toPlace, rel: "b.txt", replace: true}},
		"rights changed":   {pair{d: locked, rec: numbered}, action{do: modeAtPlace}},
		"a new folder":     {pair{d: dir}, action{do: dirToPlace, rel: "d"}},
		"gone from Drive":  {pair{rec: numbered}, action{do: forget}},
		"changed at the place, as copied in Drive": {pair{d: inDrive, l: edited, rec: &kept{ID: "a", MD5: md5A, Content: md5A,
			seen: leftSeen}}, action{do: keep}},
	})
}

func TestWhatABackupDecides(t *testing.T) {
	t.Parallel()
	put := &kept{seen: leftSeen, MD5: md5A, Content: md5A}
	elsewhere := &kept{seen: leftSeen, MD5: md5A, Content: md5A, Drive: "a (1).txt"}
	noMD5 := &kept{seen: leftSeen}
	dir := &roothelper.LocalEntry{Rel: "a.txt", Dir: true}
	requireDecisions(t, decideBackup, map[string]struct {
		p    pair
		want action
	}{
		"new at the place": {pair{l: asLeft, sum: md5A}, action{do: toDrive, dest: "a.txt", replace: true,
			sum: true}},
		"new, of another content": {pair{l: asLeft, d: newer, sum: md5A}, action{do: toDrive, dest: "a.txt",
			replace: true, sum: true}},
		"new, as Drive holds it": {pair{l: asLeft, d: inDrive, sum: md5A}, action{do: note, rec: kept{seen: leftSeen,
			MD5: md5A, Content: md5A}}},
		"new, and cannot be read": {pair{l: asLeft, d: inDrive}, action{do: fail}},
		"as it was put":           {pair{l: asLeft, rec: put, sum: md5B}, action{do: keep}},
		"changed at the place": {pair{l: edited, rec: elsewhere, sum: md5B}, action{do: toDrive, dest: "a (1).txt",
			replace: true, sum: true}},
		"rights changed": {pair{l: chmodded, rec: put, sum: md5A}, action{do: note,
			rec: kept{seen: seenOf(*chmodded), MD5: md5A, Content: md5A}}},
		"another file put in place": {pair{l: chmodded, rec: put, sum: md5B}, action{do: toDrive, dest: "a.txt",
			replace: true, sum: true}},
		"rights changed, no md5 kept": {pair{l: chmodded, d: inDrive, rec: noMD5, sum: md5A}, action{do: note,
			rec: kept{seen: seenOf(*chmodded)}}},
		"no md5 kept, nothing in Drive": {pair{l: chmodded, rec: noMD5, sum: md5A}, action{do: toDrive, dest: "a.txt",
			replace: true, sum: true}},
		"a new folder":        {pair{l: dir}, action{do: dirToDrive, dest: "a.txt"}},
		"a folder put before": {pair{l: dir, rec: &kept{Dir: true}}, action{do: keep}},
		"a file where Drive holds a folder": {pair{l: asLeft, d: &folderlist.CopyEntry{Path: "a.txt", Dir: true},
			sum: md5A}, action{do: fail}},
		"a changed file where Drive holds a folder": {pair{l: edited, rec: put,
			d: &folderlist.CopyEntry{Path: "a.txt", Dir: true}, sum: md5B}, action{do: fail}},
		"a folder where Drive holds a file": {pair{l: dir, d: inDrive}, action{do: fail}},
		"gone from the place":               {pair{d: inDrive, rec: put}, action{do: forget}},
	})
}

func TestWhatAMirrorDecides(t *testing.T) {
	t.Parallel()
	agreed := &kept{seen: leftSeen, MD5: md5A, Content: md5A}
	fromHere := &kept{seen: leftSeen, MD5: md5B, Content: md5B}
	doc := &folderlist.CopyEntry{Path: "a.txt", Version: "2025-01-02"}
	requireDecisions(t, decideMirror, map[string]struct {
		p    pair
		want action
	}{
		"new in Drive":     {pair{d: inDrive}, action{do: toPlace, rel: "a.txt", exact: true}},
		"new at the place": {pair{l: asLeft, sum: md5A}, action{do: toDrive, dest: "a.txt", sum: true}},
		"new on both, the same": {pair{d: inDrive, l: asLeft, sum: md5A}, action{do: note,
			rec: kept{seen: leftSeen, MD5: md5A, Content: md5A}}},
		"new on both, not the same": {pair{d: inDrive, l: asLeft, sum: md5B}, action{do: shelve, rel: "a.txt",
			replace: true, exact: true}},
		"as agreed": {pair{d: inDrive, l: asLeft, rec: agreed, sum: md5A}, action{do: keep}},
		"put in Drive from here, by its md5": {pair{d: putHere, l: asLeft, rec: fromHere,
			sum: md5B}, action{do: note, rec: kept{seen: leftSeen, MD5: "12", Content: md5B}}},
		"put in the mount, not in Drive yet": {pair{d: onItsWay, l: edited, rec: fromHere,
			sum: md5A}, action{do: toDrive, dest: "a.txt", replace: true, sum: true}},
		"put in Drive from here, changed since": {pair{d: putHere, l: edited, rec: fromHere,
			sum: md5A}, action{do: toDrive, dest: "a.txt", replace: true, sum: true}},
		"changed in Drive": {pair{d: newer, l: asLeft, rec: agreed, sum: md5A}, action{do: toPlace,
			rel: "a.txt", replace: true, exact: true}},
		"changed in Drive, came back": {pair{d: newer, l: edited, rec: agreed, sum: md5B}, action{do: note,
			rec: kept{seen: seenOf(*edited), MD5: md5B, Content: md5B}}},
		"changed at the place": {pair{d: inDrive, l: edited, rec: agreed, sum: md5B}, action{do: toDrive,
			dest: "a.txt", replace: true, sum: true}},
		"changed on both": {pair{d: newer, l: edited, rec: agreed, sum: "0" + md5A[1:]},
			action{do: shelve, rel: "a.txt", replace: true, exact: true}},
		"rights changed": {pair{d: inDrive, l: chmodded, rec: agreed, sum: md5A}, action{do: note,
			rec: kept{seen: seenOf(*chmodded), MD5: md5A, Content: md5A}}},
		"another file put in place": {pair{d: inDrive, l: chmodded, rec: agreed, sum: md5B}, action{do: toDrive,
			dest: "a.txt", replace: true, sum: true}},
		"deleted at the place":           {pair{d: inDrive, rec: agreed}, action{do: trashInDrive}},
		"taken off on the way to stream": {pair{d: inDrive, rec: agreed, toStream: true}, action{do: keep}},
		"put in Drive from here, deleted at the place": {pair{d: putHere, rec: fromHere},
			action{do: trashInDrive}},
		"put in the mount, deleted at the place": {pair{d: onItsWay, rec: fromHere},
			action{do: trashInDrive}},
		"deleted at the place, changed in Drive": {pair{d: newer, rec: agreed}, action{do: toPlace, rel: "a.txt",
			exact: true}},
		"put in Drive, not in its tree yet": {pair{l: asLeft, rec: &kept{seen: leftSeen}, sum: md5A}, action{do: keep}},
		"gone from both":                    {pair{rec: agreed}, action{do: forget}},
		"a Google Doc, as agreed": {pair{d: doc, l: chmodded, rec: &kept{seen: seenOf(*chmodded),
			MD5: "2025-01-02"}}, action{do: keep}},
	})
}

func TestWhatAMirrorDecidesOfAFileDeletedInDrive(t *testing.T) {
	t.Parallel()
	agreed := &kept{seen: leftSeen, MD5: md5A, Content: md5A}
	older := &kept{seen: seen{Size: 4, Mtime: 1}, MD5: md5A, Content: md5A}
	requireDecisions(t, decideMirror, map[string]struct {
		p    pair
		want action
	}{
		"the file it left": {pair{l: asLeft, rec: agreed, sum: md5A}, action{do: delAtPlace}},

		"a change its record holds": {pair{l: asLeft, rec: agreed, sum: md5B}, action{do: toDrive,
			dest: "a.txt", sum: true}},

		"encrypted": {pair{l: asLeft, rec: &kept{seen: leftSeen, MD5: md5B, Content: md5A}, sum: md5A},
			action{do: delAtPlace}},
		"a Google Doc": {pair{l: asLeft, rec: &kept{seen: leftSeen, MD5: "2025-01-02"}},
			action{do: keep}},
		"rights changed": {pair{l: chmodded, rec: agreed, sum: md5A}, action{do: delAtPlace}},
		"changed at the place": {pair{l: edited, rec: agreed, sum: md5B}, action{do: toDrive,
			dest: "a.txt", sum: true}},
		"another file put": {pair{l: chmodded, rec: agreed, sum: md5B}, action{do: toDrive,
			dest: "a.txt", sum: true}},
		"an older record, another file put": {pair{l: chmodded, rec: older, sum: md5B},
			action{do: toDrive, dest: "a.txt", sum: true}},
		"an older record, the same file": {pair{l: chmodded, rec: older, sum: md5A},
			action{do: delAtPlace}},

		"a file of no md5, rewritten in its size and time": {pair{l: chmodded, rec: &kept{seen: leftSeen}},
			action{do: toDrive, dest: "a.txt", sum: true}},

		"a link to a Google Doc whose rights changed": {pair{l: &roothelper.LocalEntry{Rel: "a.gdoc", Size: 4,
			Mtime: 1, Ctime: 7, Ino: 3}, rec: &kept{seen: leftSeen, MD5: "2025-01-02"}}, action{do: keep}},
	})
}

func TestWhatAMirrorDecidesOfAFolder(t *testing.T) {
	t.Parallel()
	inD := &folderlist.CopyEntry{Path: "a.txt", Dir: true}
	atP := &roothelper.LocalEntry{Rel: "a.txt", Dir: true}
	had := &kept{Dir: true}
	requireDecisions(t, decideMirror, map[string]struct {
		p    pair
		want action
	}{
		"on both sides":       {pair{d: inD, l: atP}, action{do: keep, set: true, rec: kept{Dir: true}}},
		"new in Drive":        {pair{d: inD}, action{do: dirToPlace, rel: "a.txt"}},
		"new at the place":    {pair{l: atP}, action{do: dirToDrive, dest: "a.txt"}},
		"gone from the place": {pair{d: inD, rec: had}, action{do: later}},
		"gone from Drive":     {pair{l: atP, rec: had}, action{do: later}},
	})
	requireDecisions(t, mirrorGoneDir, map[string]struct {
		p    pair
		want action
	}{
		"on both sides":          {pair{d: inD, l: atP, rec: had}, action{do: later}},
		"a file":                 {pair{d: inDrive, rec: &kept{MD5: md5A, Content: md5A}}, action{do: later}},
		"gone from the place":    {pair{d: inD, rec: had}, action{do: goneDir, dest: "a.txt"}},
		"taken off for a stream": {pair{d: inD, rec: had, toStream: true}, action{do: goneDir}},
		"gone from Drive":        {pair{l: atP, rec: had}, action{do: goneDir, rel: "a.txt"}},
		"gone from both":         {pair{rec: had}, action{do: forget}},
	})
}

func TestAMirrorSendsAChangeOfAFileOnItsWayOfNoMD5(t *testing.T) {
	t.Parallel()
	fresh := &folderlist.CopyEntry{Path: "a.txt", ID: "a", Version: "0", Ahead: true}
	requireDecisions(t, decideMirror, map[string]struct {
		p    pair
		want action
	}{
		"changed at the place": {pair{d: fresh, l: edited, rec: &kept{seen: leftSeen, MD5: md5A, Content: md5A},
			sum: md5B}, action{do: toDrive, dest: "a.txt", replace: true, sum: true}},
		"as left": {pair{d: fresh, l: asLeft, rec: &kept{seen: leftSeen, MD5: md5A, Content: md5A}, sum: md5A},
			action{do: keep}},
	})
}
