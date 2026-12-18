package reseal

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func Walk(store *database.Store, it stored.Item, leaf func(stored.Item) int,
	unread func(id string, err error) int,
) int {
	return walk(store, it, 0, leaf, unread)
}

func walk(store *database.Store, it stored.Item, depth int, leaf func(stored.Item) int,
	unread func(id string, err error) int,
) int {
	if it.Kind != drivekinds.KindDir || depth >= drivekinds.WalkDepth {
		return leaf(it)
	}
	entries, err := store.Children(it.ID)
	if err != nil {
		return unread(it.ID, err)
	}
	n := 0
	for _, e := range entries {
		n += walk(store, e.Item, depth+1, leaf, unread)
	}
	return n
}
