package foldercopy

import (
	"errors"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

type item struct {
	path string

	d *folderlist.CopyEntry
	l *roothelper.LocalEntry

	rec    kept
	agreed bool

	toStream bool

	file content
}

type content interface {
	md5() (string, error)
}

func (it item) left(want string) bool { return it.rec.leftAt(*it.l, want, it.file.md5) }

func (it item) sameAsDrive() (bool, error) {
	got, err := it.file.md5()
	return got == it.d.MD5, err
}

const (
	keep = iota

	forget

	note

	fail

	toPlace

	dirToPlace

	modeAtPlace

	toDrive

	dirToDrive

	shelve

	delAtPlace

	trashInDrive

	later
	goneDir
)

type action struct {
	do int

	rec kept
	set bool
	err error

	rel, dest      string
	replace, exact bool

	sum bool
}

var decisions = map[folderlist.Mode]func(item) action{
	folderlist.Download: decideDownload,
	folderlist.Backup:   decideBackup,
	folderlist.Mirror:   decideMirror,
}

func decideDownload(it item) action {
	d := it.d
	if d == nil {
		return action{do: forget}
	}
	same := it.agreed && it.rec.inDrive(it.path) == d.Path
	switch {
	case same && it.rec.MD5 == d.Version && it.rec.ReadOnly == d.ReadOnly:
		return action{do: keep}
	case same && it.rec.MD5 == d.Version:
		return action{do: modeAtPlace}
	case d.Dir:
		return action{do: dirToPlace, rel: d.Path}
	case same:
		return action{do: toPlace, rel: it.path, replace: true}
	}
	return action{do: toPlace, rel: d.Path, replace: true}
}

func decideBackup(it item) action {
	l := it.l
	if l == nil {
		return action{do: forget}
	}
	if a, as := backupAsPut(it); as {
		return a
	}
	switch {
	case it.d != nil && it.d.Dir != l.Dir:
		return action{do: fail, err: errFileAndFolder}
	case l.Dir:
		return action{do: dirToDrive, dest: l.Rel}
	case it.agreed:

		return action{do: toDrive, dest: it.rec.inDrive(l.Rel), replace: true, sum: true}
	}
	return backupNew(it)
}

func backupNew(it item) action {
	if it.d != nil && !it.d.Dir && it.d.MD5 != "" {
		if same, err := it.sameAsDrive(); err != nil {
			return action{do: fail, err: err}
		} else if same {
			return action{do: note, rec: kept{seen: seenOf(*it.l), MD5: it.d.MD5, Content: it.d.MD5}}
		}
	}
	return action{do: toDrive, dest: it.l.Rel, replace: true, sum: true}
}

var errFileAndFolder = errors.New("the place and Drive hold a file and a folder under this name: " +
	"it is backed up once one of them has another name")

func backupAsPut(it item) (action, bool) {
	l := it.l
	if !it.agreed || it.rec.Dir != l.Dir {
		return action{}, false
	}
	if l.Dir || it.rec.same(*l) {
		return action{do: keep}, true
	}
	want := it.rec.md5Of()
	if want == "" && it.d != nil && !it.d.Dir {

		want = it.d.MD5
	}
	if !it.left(want) {
		return action{}, false
	}
	rec := it.rec
	rec.seen = seenOf(*l)
	return action{do: note, rec: rec}, true
}
