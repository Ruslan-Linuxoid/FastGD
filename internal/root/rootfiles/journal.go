package rootfiles

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

type Switch struct {
	Target string          `json:"target"`
	From   folderlist.Mode `json:"from,omitempty"`
	To     folderlist.Mode `json:"to,omitempty"`
	Step   string          `json:"step,omitempty"`
}

var ErrNoSwitch = fmt.Errorf("%w: root began no change of its mode with mount mode", folderlist.ErrNotApproved)

func JournalOf(places string) string { return filepath.Join(filepath.Dir(places), "switches.json") }

func BeginSwitch(places string, s Switch) (was Switch, had bool, err error) {
	s.Target = folderlist.PlaceOf(s.Target)
	err = changeList(JournalOf(places), func(list []Switch) []Switch {
		list, was, had = begin(list, s)
		return list
	})
	return was, had, err
}

func ApproveAndBegin(places string, s Switch) (added bool, was Switch, had bool, err error) {
	s.Target = folderlist.PlaceOf(s.Target)
	var failed error
	err = changeList(JournalOf(places), func(list []Switch) []Switch {
		if added, failed = ApprovePlace(places, Place{Target: s.Target, Mode: s.To}); failed != nil {
			return list
		}
		list, was, had = begin(list, s)
		return list
	})
	return added, was, had, errors.Join(failed, err)
}

func begin(list []Switch, s Switch) ([]Switch, Switch, bool) {
	i := slices.IndexFunc(list, func(x Switch) bool { return x.Target == s.Target })
	if i < 0 {
		return append(list, s), Switch{}, false
	}
	was := list[i]
	if was.From != s.From || was.To != s.To {
		list[i] = s
	}
	return list, was, true
}

func DropSwitch(places, target string) error {
	target = folderlist.PlaceOf(target)
	return changeList(JournalOf(places), func(list []Switch) []Switch {
		return slices.DeleteFunc(list, func(x Switch) bool { return x.Target == target })
	})
}

type Journal struct{ Path, Places string }

func (j Journal) List() ([]Switch, error) { return readList[Switch](j.Path, os.Geteuid()) }

func (j Journal) Note(target, step string) error {
	found := false
	err := changeList(j.Path, func(list []Switch) []Switch {
		for i := range list {
			if list[i].Target == target {
				list[i].Step, found = step, true
			}
		}
		return list
	})
	if err == nil && !found {
		return fmt.Errorf("%s: %w", target, ErrNoSwitch)
	}
	return err
}

func (j Journal) End(target string, to folderlist.Mode) error {
	found := false
	var failed error
	err := changeList(j.Path, func(list []Switch) []Switch {
		i := slices.IndexFunc(list, func(x Switch) bool { return x.Target == target && x.To == to })
		if i < 0 {
			return list
		}
		found = true
		failed = changeList(j.Places, func(places []Place) []Place {
			return slices.DeleteFunc(places, func(pl Place) bool { return pl.Target == target && pl.Mode != to })
		})
		if failed != nil {
			return list
		}
		return slices.Delete(list, i, i+1)
	})
	if err == nil && !found {
		return fmt.Errorf("%s: %w", target, ErrNoSwitch)
	}
	return errors.Join(err, failed)
}

func TrimApprovals(places string, log *slog.Logger) error {
	var off []Place
	err := holdList(JournalOf(places), func(under []Switch) error {
		return trim(places, under, &off)
	})
	if err != nil {
		return err
	}
	for _, pl := range off {
		log.Warn("the approval of " + pl.Target + " for " + pl.Mode.Name() +
			" is taken off: no change of its mode is under way")
	}
	return nil
}

func trim(places string, under []Switch, off *[]Place) error {
	return changeList(places, func(list []Place) []Place {
		keep := map[string]Place{}
		for _, pl := range list {
			if was, ok := keep[pl.Target]; !ok || was.Mode != folderlist.Stream {
				keep[pl.Target] = pl
			}
		}
		return slices.DeleteFunc(list, func(pl Place) bool {
			changing := slices.ContainsFunc(under, func(s Switch) bool { return s.Target == pl.Target })
			if changing || keep[pl.Target] == pl {
				return false
			}
			*off = append(*off, pl)
			return true
		})
	})
}
