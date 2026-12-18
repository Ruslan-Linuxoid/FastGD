package localedits

import (
	"errors"
	"maps"
	"slices"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
)

func (m *Recorder) Unswap() error {
	moved, err := m.opt.Store.Unswapped()
	if err != nil {
		return err
	}
	order, err := swapOrder(moved)
	if err != nil {
		return err
	}
	for _, as := range order {
		if err := m.opt.Local.MoveLocal(moved[as], as, diskio.Background); err != nil {
			return err
		}
		if err := m.opt.Store.Swapped(as); err != nil {
			return err
		}
	}
	return nil
}

var errSwapLoop = errors.New("the swaps cut short take each other's names in a ring")

func swapOrder(moved map[string]string) ([]string, error) {
	left := maps.Clone(moved)
	var order []string
	for len(left) > 0 {

		had := slices.Collect(maps.Values(left))
		var now []string
		for as := range left {
			if !slices.Contains(had, as) {
				now = append(now, as)
			}
		}
		if len(now) == 0 {
			return nil, errSwapLoop
		}
		slices.Sort(now)
		for _, as := range now {
			delete(left, as)
		}
		order = append(order, now...)
	}
	return order, nil
}
