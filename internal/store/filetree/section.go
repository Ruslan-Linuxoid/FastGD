package filetree

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func (t Tree) SectionOf(id string) (string, error) { return sectionOf(t.s.Read(), id) }

func (o Ops) SectionOf(id string) (string, error) { return sectionOf(o.tx, id) }

func sectionOf(q database.DB, id string) (string, error) {
	section, err := Scalar[string](q, "section of "+id, `WITH RECURSIVE up(id, parent, n) AS (
			SELECT id, parent, 0 FROM items WHERE id = ?
			UNION ALL SELECT items.id, items.parent, up.n + 1 FROM items JOIN up ON items.id = up.parent
				WHERE up.parent NOT LIKE ':%' AND up.parent != '' AND up.n < ?
		) SELECT CASE WHEN parent = ? THEN parent ELSE id END FROM up ORDER BY n DESC LIMIT 1`,
		id, drivekinds.WalkDepth, drivekinds.SharedWithMeID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("section of %s: %w", id, database.ErrNotFound)
	}
	return section, err
}
