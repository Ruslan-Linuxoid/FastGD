package drivechanges

import (
	"errors"
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

var ErrIDReused = errors.New("Drive holds an item under the fileId of one made here")

type rule struct{}

func (rule) Keeps(ch stored.Change, before *stored.Item) (bool, error) {
	switch {
	case before == nil:
		return false, nil
	case ch.Removed:
		return before.AheadOfDrive(), nil
	case ch.Item.Version < before.RVersion:
		return true, nil
	case !before.RExists && !before.CreateTried:
		return false, fmt.Errorf("%w: %s, here %q", ErrIDReused, ch.ID, before.Name)
	}
	return false, nil
}
