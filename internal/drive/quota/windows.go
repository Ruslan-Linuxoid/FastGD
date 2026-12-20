package quota

import (
	"fmt"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
)

func recordUpload(s *database.Store, at time.Time, bytes int64, since time.Time) error {
	return s.InTx("record upload", func(tx database.Tx) error {
		if _, err := tx.Exec(`DELETE FROM uploaded WHERE at < ?`, stamps.Nanos(since)); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE uploaded SET at = ? WHERE at > ?`, stamps.Nanos(at), stamps.Nanos(at)); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO uploaded(at, bytes) VALUES (?, ?)`, stamps.Nanos(at), bytes); err != nil {
			return err
		}
		return nil
	})
}

func uploadedSince(s *database.Store, since time.Time) (int64, error) {
	var n int64
	err := s.Read().QueryRow(`SELECT coalesce(sum(bytes), 0) FROM uploaded WHERE at >= ?`, stamps.Nanos(since)).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("uploaded since: %w", err)
	}
	return n, nil
}

func addUsage(s *database.Store, at time.Time, units, bytes int64, since time.Time) error {
	return s.InTx("add usage", func(tx database.Tx) error {
		tx.Beside()
		if _, err := tx.Exec(`DELETE FROM usage WHERE minute < ?`, minuteOf(since)); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO usage(minute, units, bytes) VALUES (?, ?, ?)
			ON CONFLICT(minute) DO UPDATE SET units = units + excluded.units, bytes = bytes + excluded.bytes`,
			minuteOf(at), units, bytes)
		if err != nil {
			return err
		}
		return nil
	})
}

func UsageSince(q database.DB, since time.Time) (units, bytes int64, err error) {
	err = q.QueryRow(`SELECT coalesce(sum(units), 0), coalesce(sum(bytes), 0) FROM usage WHERE minute >= ?`,
		minuteOf(since)).
		Scan(&units, &bytes)
	if err != nil {
		return 0, 0, fmt.Errorf("usage since: %w", err)
	}
	return units, bytes, nil
}

func minuteOf(t time.Time) int64 { return t.Unix() / int64(time.Minute/time.Second) }
