package foldercopy

import (
	"slices"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

func (p *pass) run(yield Yield) {
	items := p.items()
	p.takeAll(items, yield)
	if p.row.Mode == folderlist.Mirror && !p.cut {
		p.takeGoneDirs(items, yield)
	}
	if !p.m.listed(p.row) {

		return
	}
	if p.dirty || len(p.now) != len(p.had) {
		p.m.keepState(p.row, wordsOf[p.row.Mode].write, func() error { return saveKept(p.m.l.Dir(), p.row, p.now) })
	}
}

func (p *pass) takeAll(items []item, yield Yield) {
	decide := decisions[p.row.Mode]
	for i, it := range items {
		if p.isHeld(it.path) {

			if it.agreed && p.row.Mode == folderlist.Mirror {
				p.now[it.path] = it.rec
			}
			continue
		}
		a := decide(it)
		if a.do == later && it.agreed {
			p.now[it.path] = it.rec
		}
		p.do(it, a)
		if !p.goesOn(yield) {
			p.carry(items[i+1:])
			return
		}
	}
}

func (p *pass) carry(items []item) {
	for _, it := range items {
		if it.agreed {
			p.now[it.path] = it.rec
		}
	}
}

func (p *pass) takeGoneDirs(items []item, yield Yield) {
	for _, it := range slices.Backward(items) {
		if !p.isHeld(it.path) {
			p.do(it, mirrorGoneDir(it))
		}
		if !p.goesOn(yield) {
			return
		}
	}
}

func (p *pass) walked(start time.Time) { p.m.walkedAt(p.row.Target, start, !p.cut) }

func (p *pass) found(changed bool) bool { return !changed && !p.failed && !p.cut }

func (p *pass) goesOn(yield Yield) bool {
	if yield() != nil || !p.m.listed(p.row) {
		p.cut = true
	}
	return !p.cut
}

func (p *pass) driveChanged() bool {
	for path, e := range p.drive {
		if rec, ok := p.had[path]; !ok || rec.Dir != e.Dir || !e.Dir && rec.MD5 != e.Version {
			return true
		}
	}
	for path := range p.had {
		if _, ok := p.drive[path]; !ok {
			return true
		}
	}
	return false
}
