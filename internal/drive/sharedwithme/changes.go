package sharedwithme

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

func sharedRow(r string) string {
	return r + ".shared = 1 OR " + r + ".parent = '" + drivekinds.SharedWithMeID + "'"
}

func placeRow(r string) string {
	return `EXISTS (SELECT 1 FROM items s WHERE s.target = ` + r + `.id AND s.target != ''
		AND (s.shared = 1 OR s.parent = '` + drivekinds.SharedWithMeID + `'))`
}

func dirRow(r string) string { return r + ".kind = " + strconv.Itoa(int(drivekinds.KindDir)) }

const sharedPlaces = "shared_places"

const placesKept = 16384

func sharedTriggers(kept int) string {
	listed := strings.Fields("id kind mime name parent trashed shared ctime target")
	placed := strings.Fields("id parent kind trashed")
	count := `UPDATE state SET value = CAST(value AS INTEGER) + 1 WHERE key = '` + statekeys.SharedChanges.String() + `';`
	prune := fmt.Sprintf(`DELETE FROM %[1]s WHERE seq <= (SELECT max(seq) FROM %[1]s) - %[2]d;`, sharedPlaces, kept)
	return fmt.Sprintf(`
INSERT OR IGNORE INTO state(key, value) VALUES ('%[1]s', '0');
CREATE TABLE IF NOT EXISTS %[10]s (seq INTEGER PRIMARY KEY AUTOINCREMENT, id TEXT NOT NULL);

DROP TRIGGER IF EXISTS shared_dir_changed;
CREATE TRIGGER shared_dir_changed
AFTER UPDATE OF id, parent, kind, trashed ON items
WHEN (%[11]s OR %[12]s) AND (%[8]s)
BEGIN INSERT INTO %[10]s(id) VALUES (OLD.id), (NEW.id); %[13]s END;

DROP TRIGGER IF EXISTS shared_dir_made;
CREATE TRIGGER shared_dir_made
AFTER INSERT ON items
WHEN %[12]s
BEGIN INSERT INTO %[10]s(id) VALUES (NEW.id); %[13]s END;

DROP TRIGGER IF EXISTS shared_dir_gone;
CREATE TRIGGER shared_dir_gone
AFTER DELETE ON items
WHEN %[11]s
BEGIN INSERT INTO %[10]s(id) VALUES (OLD.id); %[13]s END;

DROP TRIGGER IF EXISTS shared_changed;
CREATE TRIGGER shared_changed
AFTER UPDATE OF %[9]s ON items
WHEN (%[2]s OR %[3]s) AND (%[7]s) OR (%[4]s OR %[5]s) AND (%[8]s)
BEGIN %[6]s END;

DROP TRIGGER IF EXISTS shared_made;
CREATE TRIGGER shared_made
AFTER INSERT ON items
WHEN %[3]s OR %[5]s
BEGIN %[6]s END;

DROP TRIGGER IF EXISTS shared_gone;
CREATE TRIGGER shared_gone
AFTER DELETE ON items
WHEN %[2]s OR %[4]s
BEGIN %[6]s END;
`, statekeys.SharedChanges, sharedRow("OLD"), sharedRow("NEW"), placeRow("OLD"), placeRow("NEW"), count,
		changed(listed...), changed(placed...), strings.Join(listed, ", "), sharedPlaces, dirRow("OLD"),
		dirRow("NEW"), prune)
}

func changed(cols ...string) string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = "NEW." + c + " != OLD." + c
	}
	return strings.Join(out, " OR ")
}

func sharedChanges(r database.DB) (int64, error) {
	var n int64
	err := r.QueryRow(`SELECT coalesce((SELECT CAST(value AS INTEGER) FROM state WHERE key = ?), -1)`,
		statekeys.SharedChanges).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("the changes of Shared with me: %w", err)
	}
	return n, nil
}

func placesSince(r database.DB, seen int64) (ids []string, last int64, whole bool, err error) {
	rows, err := r.Query(`SELECT seq, id FROM `+sharedPlaces+` WHERE seq > ? ORDER BY seq`, seen)
	if err != nil {
		return nil, 0, false, fmt.Errorf("the folders changed: %w", err)
	}
	defer rows.Close()
	last, whole = seen, true
	for rows.Next() {
		var seq int64
		var id string
		if err := rows.Scan(&seq, &id); err != nil {
			return nil, 0, false, fmt.Errorf("the folders changed: %w", err)
		}
		whole = whole && seq == last+1
		last = seq
		ids = append(ids, id)
	}
	return ids, last, whole, rows.Err()
}

func placesLast(r database.DB) (int64, error) {
	var last int64
	if err := r.QueryRow(`SELECT coalesce(max(seq), 0) FROM ` + sharedPlaces).Scan(&last); err != nil {
		return 0, fmt.Errorf("the folders changed: %w", err)
	}
	return last, nil
}
