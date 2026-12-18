package foldercopy

import (
	"fmt"
	"path/filepath"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

func (p *pass) do(it item, a action) {
	if towardsDrive(a) && p.folders.ReadOnly() {
		if it.agreed || a.do == goneDir {
			p.now[it.path] = it.rec
		}
		p.failed = true
		return
	}
	switch a.do {
	case keep, later, forget, note:
		p.record(it, a)
	case fail:
		p.stepFailed(it, a.err)
	case goneDir:
		p.takeGoneDir(it, a)
	default:
		p.dirty = true
		if err := p.step(it, a); err != nil {
			p.stepFailed(it, err)
			return
		}
		p.acted = true
		p.m.succeeded(p.row.Target, it.path)
	}
}

func towardsDrive(a action) bool {
	switch a.do {
	case toDrive, dirToDrive, shelve, trashInDrive:
		return true
	case goneDir:
		return a.dest != ""
	}
	return false
}

func (p *pass) record(it item, a action) {
	switch {
	case a.do == forget:
		delete(p.now, it.path)
		p.dirty = true
	case a.do == note:
		p.now[it.path], p.dirty, p.acted = a.rec, true, true
	case a.do == keep && a.set:
		p.now[it.path] = a.rec
	case a.do == keep && it.agreed:
		p.now[it.path] = it.rec
	}
}

func (p *pass) stepFailed(it item, err error) {
	name, what := it.path, wordsOf[p.row.Mode].step
	if it.d != nil && p.row.Mode == folderlist.Download {
		name = it.d.Path
	}
	if p.row.Mode == folderlist.Mirror && (it.d != nil && it.d.Dir || it.l != nil && it.l.Dir) {
		what += " the folder"
	}
	p.m.Failed(p.row.Target, it.path, what+" "+name, err)
	p.failed = true
	if it.agreed {
		p.now[it.path] = it.rec
	}
}

func (p *pass) step(it item, a action) error {
	target, c := p.row.Target, p.m.copier
	switch a.do {
	case toPlace:
		return p.toPlace(*it.d, a)
	case dirToPlace, modeAtPlace:
		return p.atPlace(it, a)
	case toDrive, dirToDrive:
		return p.toDrive(it, a)
	case shelve:
		p.sent = true
		err := p.folders.ShelveWritten(p.ctx, p.row.Folder, it.d.Path, func() error {
			_, _, err := c.Put(roothelper.PutStep{Root: target, Rel: it.path, Source: p.src, Dest: it.path, Replace: true})
			return err
		})
		if err != nil {
			return err
		}
		return p.toPlace(*it.d, a)
	case delAtPlace:

		_, err := c.Step(roothelper.CopyStep{Op: roothelper.StepDel, Root: target, Rel: it.path, Source: p.src,
			Left: it.l, MD5: it.rec.md5Of()})
		return err
	case trashInDrive:
		return p.folders.TrashBelow(p.ctx, p.row.Folder, it.d.Path)
	}
	return fmt.Errorf("no step of the kind %d", a.do)
}

func (p *pass) atPlace(it item, a action) error {
	target, c := p.row.Target, p.m.copier
	if a.do == dirToPlace {
		rel, err := c.Step(roothelper.CopyStep{Op: roothelper.StepDir, Root: target, Rel: a.rel, Source: p.src})
		if err == nil {
			p.now[rel] = copiedOf(*it.d, rel)
		}
		return err
	}
	_, err := c.Step(roothelper.CopyStep{Op: roothelper.StepMode, Root: target, Rel: it.path, Source: p.src,
		ReadOnly: it.d.ReadOnly})
	if err == nil {
		rec := it.rec
		rec.ReadOnly = it.d.ReadOnly
		p.now[it.path] = rec
	}
	return err
}

func (p *pass) toPlace(d folderlist.CopyEntry, a action) error {
	at, err := p.m.copier.PlaceFile(roothelper.CopyStep{Op: roothelper.StepFile, Root: p.row.Target, Rel: a.rel,
		Source: filepath.Join(p.src, d.Path), MD5: d.MD5, Mtime: d.Mtime, ReadOnly: d.ReadOnly, Replace: a.replace,

		Check: d.MD5 != "" && !d.Ahead})
	if err != nil {
		return err
	}
	rel := at.Rel
	if a.exact && rel != a.rel {

		return fmt.Errorf("%s went to the place as %s: another file is at its path", d.Path, rel)
	}
	rec := copiedOf(d, rel)
	rec.seen = seenOf(at)
	p.now[rel] = rec
	return nil
}

func (p *pass) toDrive(it item, a action) error {
	p.sent = true
	l := *it.l
	to, sum, err := p.m.copier.Put(roothelper.PutStep{Root: p.row.Target, Rel: l.Rel, Source: p.src, Dest: a.dest,
		Dir: a.do == dirToDrive, Replace: a.replace})
	if err != nil {
		return err
	}
	rec := kept{Dir: l.Dir}
	if to != l.Rel {
		rec.Drive = to
	}
	if !l.Dir {
		rec.seen = seenOf(l)
	}
	if a.sum && !l.Dir {

		rec.MD5, rec.Content = sum, sum
	}
	p.now[it.path] = rec
	return nil
}

func (p *pass) takeGoneDir(it item, a action) {
	var err error
	switch {
	case a.dest != "":
		err = p.folders.TrashBelow(p.ctx, p.row.Folder, a.dest)
	case a.rel != "":
		_, err = p.m.copier.Step(roothelper.CopyStep{Op: roothelper.StepDel, Root: p.row.Target, Rel: a.rel,
			Source: p.src, Dir: true})
	}
	p.now[it.path], p.dirty = it.rec, true
	if err != nil {
		p.m.Failed(p.row.Target, it.path, "mirror the deletion of the folder "+it.path, err)
		p.failed = true
	}
}

func copiedOf(d folderlist.CopyEntry, rel string) kept {
	c := kept{ID: d.ID, MD5: d.Version, Content: d.MD5, ReadOnly: d.ReadOnly, Dir: d.Dir}
	if d.Path != rel {
		c.Drive = d.Path
	}
	if !d.Dir {
		c.Size, c.Mtime = d.Size, d.Mtime.UnixNano()
	}
	return c
}
