package recovery

import (
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const contentLocal = `(dirty = 1 OR r_exists = 0)`

func unsent(old *database.ReadOnly) ([]stored.Item, error) {
	var out []stored.Item
	err := old.Snapshot(func(q database.DB) error {
		var err error
		out, err = database.ItemsWhere(q, contentLocal+
			` AND service = 0 AND note_for = 0 AND trashed = 0 AND kind = CAST(? AS INTEGER) ORDER BY ino`,
			drivekinds.KindFile)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("unsent: %w", err)
	}
	return out, nil
}
