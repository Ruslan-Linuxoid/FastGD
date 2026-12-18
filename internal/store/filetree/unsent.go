package filetree

import (
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const goneUnsent = `trashed = 1 AND r_exists = 0 AND create_tried = 0`

func (t Tree) Unsent() ([]stored.Item, error) {
	out, err := database.ItemsWhere(t.s.Read(), goneUnsent)
	if err != nil {
		return nil, fmt.Errorf("unsent: %w", err)
	}
	return out, nil
}
