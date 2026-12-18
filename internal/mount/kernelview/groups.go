package kernelview

import (
	"slices"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type group struct {
	parent, name string
}

type groupSet map[group]struct{}

func (gs groupSet) add(items ...stored.Item) {
	for _, it := range items {
		gs[group{it.Parent, it.GroupName()}] = struct{}{}
	}
}

type noted struct {
	groups groupSet
	before map[group][]string
	links  []stored.Item
}

func (v *View) note(items []stored.Item, ids []string, folder bool) (noted, error) {
	n := noted{groups: groupSet{}}
	n.groups.add(items...)
	var err error
	if folder {
		n.links, err = v.store.Shortcuts()
	} else {
		for _, id := range ids {
			var sc []stored.Item
			if sc, err = v.store.ShortcutsTo(id); err != nil {
				break
			}
			n.links = append(n.links, sc...)
		}
	}
	n.groups.add(n.links...)
	n.before = v.names(n.groups)
	return n, err
}

func (v *View) names(gs groupSet) map[group][]string {
	out := make(map[group][]string, len(gs))
	for g := range gs {
		names, err := v.store.SiblingNames(g.parent, g.name)
		if err != nil {
			v.log.Warn("names of a changed folder", "parent", g.parent, "err", err)
			continue
		}
		out[g] = names
	}
	return out
}

func (v *View) tell(n noted, after map[group][]string, quiet groupSet) {
	notes := make([]Note, 0, len(n.links))
	for _, l := range n.links {
		notes = append(notes, Note{Kind: Attrs, Ino: uint64(l.Ino)})
	}
	for g := range n.groups {
		if _, ok := quiet[g]; ok && len(n.before[g]) == 1 && slices.Equal(n.before[g], after[g]) {
			continue
		}
		parent, err := v.store.ByID(g.parent)
		if err != nil {
			continue
		}

		names := slices.Concat(n.before[g], after[g])
		slices.Sort(names)
		for _, name := range slices.Compact(names) {
			notes = append(notes, Note{Kind: Entry, Ino: uint64(parent.Ino), Name: name})
		}
	}
	v.pass(notes)
}

func restated(applied []stored.Applied) groupSet {
	quiet, moved := groupSet{}, groupSet{}
	for _, a := range applied {
		if a.Before != nil && a.After != nil &&
			a.Before.Parent == a.After.Parent && a.Before.GroupName() == a.After.GroupName() {
			quiet.add(*a.After)
			continue
		}
		for _, it := range []*stored.Item{a.Before, a.After} {
			if it != nil {
				moved.add(*it)
			}
		}
	}
	for g := range moved {
		delete(quiet, g)
	}
	return quiet
}
