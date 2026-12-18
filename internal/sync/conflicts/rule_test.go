package conflicts

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type keepLocal struct{}

func (keepLocal) Keeps(ch stored.Change, before *stored.Item) (bool, error) {
	switch {
	case before == nil:
		return false, nil
	case ch.Removed:
		return before.AheadOfDrive(), nil
	}
	return ch.Item.Version < before.RVersion, nil
}
