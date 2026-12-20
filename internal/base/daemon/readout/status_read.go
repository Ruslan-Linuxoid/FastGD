package readout

import (
	"fmt"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"strconv"
	"strings"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/quota"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/upload"
)

func tally(q database.DB) (dirtyFiles int, dirtyBytes int64, lostFiles int, err error) {
	err = q.QueryRow(`SELECT count(*), coalesce(sum(size), 0) FROM items WHERE dirty = 1 AND trashed = 0 `+
		`AND lost = 0 AND service = 0`).Scan(&dirtyFiles, &dirtyBytes)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("status: %w", err)
	}
	err = q.QueryRow(`SELECT count(*) FROM items
		WHERE lost = 1 AND kind = CAST(? AS INTEGER) AND trashed = 0 AND note_for = 0`,
		drivekinds.KindFile).Scan(&lostFiles)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("status: %w", err)
	}
	return dirtyFiles, dirtyBytes, lostFiles, nil
}

func failingIn(q database.DB) ([]Failing, error) {
	ops, err := upload.FailingIn(q)
	if err != nil {
		return nil, err
	}
	failing := make([]Failing, 0, len(ops))
	for _, op := range ops {
		failing = append(failing, Failing{Ino: op.Ino, Attempts: op.Attempts, NextTry: op.NextTry, LastError: op.LastError})
	}
	return failing, nil
}

func readTimes(q database.DB, st *Status, since time.Time) error {
	discarded, err := statekeys.Value(q, statekeys.Discarded)
	if err != nil {
		return fmt.Errorf("status: %w", err)
	}

	if at, what, ok := strings.Cut(discarded, " "); ok {
		if n, err := strconv.ParseInt(at, 10, 64); err == nil {
			st.Discarded, st.DiscardedWhat = stamps.FromNanos(n), what
		}
	}
	poll, err := statekeys.Value(q, statekeys.LastPoll)
	if err != nil {
		return fmt.Errorf("status: %w", err)
	}
	st.LastPoll = stamps.ParseNanos(poll)
	if st.DayUnits, st.DayBytes, err = quota.UsageSince(q, since); err != nil {
		return err
	}
	undone, err := statekeys.Value(q, statekeys.Undone)
	if err != nil {
		return fmt.Errorf("status: %w", err)
	}
	if at, what, ok := stamps.Parse(undone); ok {
		st.Undone, st.UndoneWhat = at, what
	}
	readOnly, err := statekeys.Value(q, statekeys.ReadOnly)
	if err != nil {
		return fmt.Errorf("status: %w", err)
	}
	st.ReadOnly = readOnly == "true"
	return nil
}
