package foldercopy

import (
	"cmp"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
)

func decideMirror(it item) action {
	d, l := it.d, it.l
	if d != nil && d.Dir || l != nil && l.Dir || it.rec.Dir {
		return mirrorDir(it)
	}
	switch {
	case d != nil && l != nil:
		return mirrorBoth(it)
	case d != nil:
		return mirrorInDrive(it)
	case l != nil:
		return mirrorAtPlace(it)
	}
	return action{do: forget}
}

func mirrorInDrive(it item) action {
	if it.driveChanged() {
		return action{do: toPlace, rel: it.d.Path, exact: true}
	}

	if it.toStream {
		return action{do: keep}
	}
	return action{do: trashInDrive}
}

func mirrorAtPlace(it item) action {
	want := it.rec.md5Of()
	if !it.agreed {
		return action{do: toDrive, dest: it.l.Rel, sum: true}
	}
	if want == "" {

		link := drivekinds.IsLinkName(it.l.Rel) && it.rec.untouched(*it.l)
		if !it.rec.same(*it.l) && !link {
			return action{do: toDrive, dest: it.l.Rel, sum: true}
		}
		return action{do: keep}
	}
	if !it.left(want) {
		return action{do: toDrive, dest: it.l.Rel, sum: true}
	}
	if !it.rec.takenOff(*it.l, func() string { return want }, it.file.md5) {
		return action{do: toDrive, dest: it.l.Rel, sum: true}
	}
	return action{do: delAtPlace}
}

func mirrorBoth(it item) action {
	d, l := it.d, it.l
	driveNew, localNew := mirrorNew(it)
	if a, as := mirrorSame(it, driveNew, localNew); as {
		return a
	}
	switch {
	case driveNew && localNew:
		return action{do: shelve, rel: d.Path, replace: true, exact: true}
	case driveNew:
		return action{do: toPlace, rel: d.Path, replace: true, exact: true}
	case localNew:
		return action{do: toDrive, dest: l.Rel, replace: true, sum: true}
	case it.rec.MD5 != d.Version && !d.Ahead:

		rec := it.rec
		rec.MD5, rec.Content, rec.seen = d.Version, d.MD5, seenOf(*l)
		return action{do: note, rec: rec}
	case !it.rec.same(*l):

		rec := it.rec
		rec.seen = seenOf(*l)
		return action{do: note, rec: rec}
	}
	return action{do: keep}
}

func mirrorNew(it item) (driveNew, localNew bool) {
	driveNew = it.driveChanged()
	want := cmp.Or(it.d.MD5, it.rec.md5Of())
	localNew = want != "" && (!it.agreed || !it.left(want))
	return driveNew, localNew
}

func mirrorSame(it item, driveNew, localNew bool) (action, bool) {
	if !driveNew || it.d.MD5 == "" {
		return action{}, false
	}
	same, err := it.sameAsDrive()
	switch {
	case same && err == nil:
		return action{do: note, rec: kept{MD5: it.d.Version, Content: it.d.MD5, seen: seenOf(*it.l)}}, true
	case err != nil && localNew:
		return action{do: fail, err: err}, true
	}
	return action{}, false
}

func mirrorDir(it item) action {
	inDrive, inPlace := it.d != nil && it.d.Dir, it.l != nil && it.l.Dir
	switch {
	case inDrive && inPlace:
		return action{do: keep, set: true, rec: kept{Dir: true}}
	case it.agreed:
		return action{do: later}
	case inDrive:
		return action{do: dirToPlace, rel: it.path}
	}
	return action{do: dirToDrive, dest: it.path}
}

func mirrorGoneDir(it item) action {
	inDrive, inPlace := it.d != nil && it.d.Dir, it.l != nil && it.l.Dir
	switch {
	case !it.agreed || !it.rec.Dir || inDrive && inPlace:
		return action{do: later}
	case inPlace:
		return action{do: goneDir, rel: it.path}
	case !inDrive:
		return action{do: forget}
	case it.toStream:

		return action{do: goneDir}
	}
	return action{do: goneDir, dest: it.path}
}

func (it item) driveChanged() bool {
	putHere := it.rec.MD5 != "" && it.d.MD5 == it.rec.MD5
	return !it.agreed || it.rec.MD5 != it.d.Version && !putHere && !it.d.Ahead
}
