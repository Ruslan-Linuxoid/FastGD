package quota

import (
	"fmt"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"strconv"
	"strings"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
)

type Notes struct {
	UploadsRefused string

	LoginNeeded time.Time

	DownloadRefused, AbuseRefused time.Time
	RefusedID, AbusiveID          string

	CacheLimit   int64
	CacheLimitBy string
}

func ReadNotes(q database.DB) (Notes, error) {
	var n Notes
	var v [5]string
	for i, key := range []statekeys.Key{statekeys.UploadsRefused, statekeys.LoginNeeded, statekeys.DownloadRefused,
		statekeys.AbuseRefused, statekeys.CacheLimit} {
		var err error
		if v[i], err = statekeys.Value(q, key); err != nil {
			return n, fmt.Errorf("status: %w", err)
		}
	}
	n.UploadsRefused = v[0]
	if v[1] != "" {
		n.LoginNeeded = stamps.ParseNanos(v[1])
	}
	if at, id, ok := stamps.Parse(v[2]); ok {
		n.DownloadRefused, n.RefusedID = at, id
	}
	if at, id, ok := stamps.Parse(v[3]); ok {
		n.AbuseRefused, n.AbusiveID = at, id
	}
	if bytes, by, ok := strings.Cut(v[4], " "); ok {
		if limit, err := strconv.ParseInt(bytes, 10, 64); err == nil {
			n.CacheLimit, n.CacheLimitBy = limit, by
		}
	}
	return n, nil
}

func keptRefusal(s *database.Store, state statekeys.Key) (string, bool, error) {
	v, ok, err := s.GetState(state)
	if err != nil || !ok {
		return "", false, err
	}
	_, id, ok := stamps.Parse(v)
	return id, ok, nil
}

func refuseAbusive(s *database.Store, at time.Time, id string) error {
	return s.InTx("refuse an abusive file", func(tx database.Tx) error {
		_, err := tx.Exec(`UPDATE items SET denied = denied | ? WHERE id = ?`, drivekinds.DenyDownload, id)
		if err != nil {
			return err
		}
		return tx.SetState(statekeys.AbuseRefused, stamps.Of(at, id))
	})
}

func keptQuota(s *database.Store) (limit, usage, files int64, filesKnown, ok bool, err error) {
	v, found, err := s.GetState(statekeys.Quota)
	if err != nil {
		return 0, 0, 0, false, false, err
	}
	if !found {
		return 0, 0, 0, false, false, nil
	}
	parts := strings.Fields(v)
	if len(parts) != 2 && len(parts) != 3 {
		return 0, 0, 0, false, false, nil
	}
	n := make([]int64, len(parts))
	for i, p := range parts {
		var perr error
		if n[i], perr = strconv.ParseInt(p, 10, 64); perr != nil {

			return 0, 0, 0, false, false, nil
		}
	}
	if len(n) == 2 {
		return n[0], n[1], 0, false, true, nil
	}
	return n[0], n[1], n[2], true, true, nil
}
