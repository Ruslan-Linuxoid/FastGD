package databasemigrations

import (
	"fmt"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func Open(path string) (*database.Store, error) {
	s, v, err := database.OpenForUpgrade(path)
	if err != nil {
		return nil, err
	}
	if err := upgrade(s, v); err != nil {
		s.Close()
		return nil, fmt.Errorf("upgrade %s: %w", path, err)
	}
	if err := database.UpgradeOf(s).Ready(); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

const schemaV31 = 31

type step struct {
	from, to int
	run      func(s *database.Store) error
}

func steps() []step {
	return []step{
		{schemaV26, schemaV27, addShared},
		{schemaV27, schemaV28, addSeal},
		{schemaV28, schemaV29, addNotMine},
		{schemaV29, schemaV30, addSealedFolder},
		{schemaV30, schemaV31, addResealOnly},
	}
}

func upgrade(s *database.Store, v int) error {
	from := v
	for _, st := range steps() {
		if v != st.from {
			continue
		}
		if err := st.run(s); err != nil {
			return err
		}
		v = st.to
	}
	if v == from {
		return nil
	}
	return database.UpgradeOf(s).Step(func(tx database.DB) error {
		_, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, v))
		return err
	})
}

func addShared(s *database.Store) error {
	return database.UpgradeOf(s).Step(func(tx database.DB) error {
		return addColumn(tx, "shared INTEGER NOT NULL DEFAULT 0")
	})
}

func addSeal(s *database.Store) error {
	return database.UpgradeOf(s).Step(func(tx database.DB) error {
		for _, col := range []string{"seal_size INTEGER NOT NULL DEFAULT 0", "open_md5 TEXT NOT NULL DEFAULT ''"} {
			if err := addColumn(tx, col); err != nil {
				return err
			}
		}
		return nil
	})
}

func addNotMine(s *database.Store) error {
	return database.UpgradeOf(s).Step(func(tx database.DB) error {
		return addColumn(tx, "not_mine INTEGER NOT NULL DEFAULT 0")
	})
}

func addSealedFolder(s *database.Store) error {
	return database.UpgradeOf(s).Step(func(tx database.DB) error {
		if err := addColumn(tx, "sealed_folder INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
		if _, err := tx.Exec(`DROP INDEX IF EXISTS items_sealed`); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM state WHERE key = 'sealed_folders'`)
		return err
	})
}

func addResealOnly(s *database.Store) error {
	return database.UpgradeOf(s).Step(func(tx database.DB) error {
		return addColumn(tx, "reseal_only INTEGER NOT NULL DEFAULT 0")
	})
}

func addColumn(tx database.DB, col string) error {
	name, _, _ := strings.Cut(col, " ")
	have, err := hasColumn(tx, "items", name)
	if err != nil || have {
		return err
	}
	_, err = tx.Exec(`ALTER TABLE items ADD COLUMN ` + col)
	return err
}

func hasColumn(q database.DB, table, col string) (bool, error) {
	var n int
	err := q.QueryRow(`SELECT count(*) FROM pragma_table_info(?) WHERE name = ?`, table, col).Scan(&n)
	return n > 0, err
}
