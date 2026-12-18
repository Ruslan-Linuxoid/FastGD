package foldercopy

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

type pass struct {
	ctx      context.Context
	m        *Copies
	folders  Mount
	row      folderlist.Row
	src      string
	had, now map[string]kept

	tree  []folderlist.CopyEntry
	drive map[string]folderlist.CopyEntry

	local map[string]roothelper.LocalEntry
	order []string
	held  map[string]bool

	dirty, acted, sent, failed, cut bool
}

type words struct {
	listFolder, read, write, listPlace, link, step string
}

var wordsOf = map[folderlist.Mode]words{
	folderlist.Download: {"list the folder of a copy", "read what a copy copied", "write what a copy copied",
		"list the place of a copy", "", "copy"},
	folderlist.Backup: {"list the folder of a backup", "read what a backup put in Drive",
		"write what a backup put in Drive", "list the place of a backup", "a link is not backed up", "back up"},
	folderlist.Mirror: {"list the folder of a mirror", "read what a mirror agreed on",
		"write what a mirror agreed on", "list the place of a mirror", "a link is not mirrored", "mirror"},
}

func (m *Copies) newPass(ctx context.Context, folders Mount, r folderlist.Row) (*pass, bool) {
	if !m.listed(r) {
		return nil, false
	}
	f, err := folders.Folder(r.Folder)
	if err != nil || f.Gone != "" || f.Ino == 0 {
		return nil, false
	}
	w := wordsOf[r.Mode]
	tree, err := folders.CopyTree(r.Folder)
	if err != nil {
		m.Failed(r.Target, "", w.listFolder, err)
		return nil, false
	}
	had, err := loadKept(m.l.Dir(), r, sealedFolder(folders, r))
	if err != nil {
		m.Failed(r.Target, "", w.read, err)
		return nil, false
	}
	p := &pass{ctx: ctx, m: m, folders: folders, row: r, src: m.l.Source(f), had: had, now: map[string]kept{},
		tree: tree, drive: make(map[string]folderlist.CopyEntry, len(tree))}
	for _, e := range tree {
		p.drive[e.Path] = e
	}
	return p, true
}

func (p *pass) listPlace() bool {
	w := wordsOf[p.row.Mode]
	entries, err := p.m.copier.List(p.row.Target, p.src)
	if err != nil {
		p.m.Failed(p.row.Target, "", w.listPlace, err)
		return false
	}
	p.local, p.held = make(map[string]roothelper.LocalEntry, len(entries)), map[string]bool{}
	for _, e := range entries {
		switch {
		case e.Link:
			p.m.Failed(p.row.Target, "link:"+e.Rel, w.link, errLinkSkipped)
			p.held[e.Rel] = true
		case Held(e):
			p.held[e.Rel] = true
		default:
			p.local[e.Rel] = e
			p.order = append(p.order, e.Rel)
		}
	}
	return true
}

func (p *pass) isHeld(path string) bool {
	for len(p.held) > 0 {
		if p.held[path] {
			return true
		}
		cut := strings.LastIndexByte(path, '/')
		if cut < 0 {
			return false
		}
		path = path[:cut]
	}
	return false
}

func (p *pass) itemAt(path string, d *folderlist.CopyEntry) item {
	it := item{path: path, d: d, toStream: p.row.ToStream}
	it.rec, it.agreed = p.had[path]
	if it.agreed && !it.rec.Dir && it.rec.Content == "" && d != nil && !d.Dir && d.MD5 != "" &&
		it.rec.MD5 == d.Version {

		it.rec.Content, p.dirty = d.MD5, true
	}
	if l, ok := p.local[path]; ok {
		it.l, it.file = &l, placeFile{p, path}
	}
	return it
}

type placeFile struct {
	p    *pass
	path string
}

func (f placeFile) md5() (string, error) { return f.p.m.copier.Sum(f.p.row.Target, f.p.src, f.path) }

func (p *pass) items() []item {
	var out []item
	switch p.row.Mode {
	case folderlist.Download:
		out = p.downloadItems()
	case folderlist.Backup:
		for _, path := range p.order {
			out = append(out, p.itemAt(path, p.driveAt(path)))
		}
	case folderlist.Mirror, folderlist.Stream:
		for _, path := range p.bothSides() {
			out = append(out, p.itemAt(path, p.driveAt(path)))
		}
	}
	return out
}

func (p *pass) downloadItems() []item {
	at, of := make(map[string]string, len(p.had)), make(map[string]string, len(p.had))
	for _, d := range p.tree {
		of[d.ID] = d.Path
	}
	for path, k := range p.had {
		if _, there := of[k.ID]; there {
			at[k.ID] = path
		}
	}
	taken := make(map[string]bool, len(at))
	for _, path := range at {
		taken[path] = true
	}
	out := make([]item, 0, len(p.tree))
	for i := range p.tree {
		d := &p.tree[i]
		path, ok := at[d.ID]
		if !ok && taken[d.Path] {
			p.m.Failed(p.row.Target, d.Path, "copy "+d.Path,
				errors.New("the copy keeps another item of Drive at its path of the place"))
			p.failed = true
			continue
		}
		if !ok {
			path = d.Path
		}
		out = append(out, p.itemAt(path, d))
	}
	return out
}

func (p *pass) driveAt(path string) *folderlist.CopyEntry {
	if d, ok := p.drive[path]; ok {
		return &d
	}
	return nil
}

func (p *pass) bothSides() []string {
	seen := map[string]bool{}
	for path := range p.drive {
		seen[path] = true
	}
	for path := range p.local {
		seen[path] = true
	}
	for path := range p.had {
		seen[path] = true
	}
	paths := make([]string, 0, len(seen))
	for path := range seen {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	return paths
}
