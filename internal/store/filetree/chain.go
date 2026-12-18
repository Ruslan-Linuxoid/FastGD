package filetree

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func Chain(items interface {
	ByID(id string) (stored.Item, error)
}, id string,
) ([]string, error) {
	out := []string{id}
	for range drivekinds.WalkDepth {
		it, err := items.ByID(id)
		switch {
		case errors.Is(err, database.ErrNotFound):
			return out, nil
		case err != nil:
			return nil, fmt.Errorf("the folders above %s: %w", id, err)
		case it.Parent == "" || slices.Contains(out, it.Parent):
			return out, nil
		}
		id = it.Parent
		out = append(out, id)
	}
	return out, nil
}
