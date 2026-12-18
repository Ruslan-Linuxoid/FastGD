package filesystem

import (
	"errors"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func serviceIn(parent stored.Item, name string) bool {
	return parent.Service || drivekinds.IsServiceName(name)
}

var errHoldsDriveItems = errors.New("an item of Drive cannot become a service item")

func serviceAfterMove(store *database.Store, src, dst stored.Item, name string) (*bool, error) {
	switch {
	case src.Service && !dst.Service && !drivekinds.IsServiceName(name):
		return new(bool), nil
	case !src.Service && dst.Service:
		held, err := store.HoldsDriveItems(src.ID)
		if err != nil {
			return nil, err
		}
		if held {
			return nil, errHoldsDriveItems
		}
		on := true
		return &on, nil
	}
	return nil, nil
}
