package readout

import (
	"errors"
	"fmt"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/quota"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/upload"
)

type Failing struct {
	Ino  stored.Ino
	Path string

	Attempts  int
	NextTry   time.Time
	LastError string
}

type Status struct {
	DirtyFiles int
	DirtyBytes int64

	Waiting int

	LostFiles int

	Discarded     time.Time
	DiscardedWhat string

	Undone     time.Time
	UndoneWhat string

	UploadsRefused string

	LoginNeeded time.Time

	ReadOnly bool

	CacheLimit   int64
	CacheLimitBy string
	Failing      []Failing
	LastPoll     time.Time

	DayUnits int64
	DayBytes int64

	DownloadRefused time.Time
	RefusedPath     string

	AbuseRefused time.Time
	AbusivePath  string

	SealRefused time.Time
	SealedPath  string

	SealUnmarked time.Time
	UnmarkedPath string

	SealInside time.Time
	InsidePath string

	SealedOutside []string

	DriveSealed bool

	SealLeft int

	CannotSeal []string
}

func ReadStatus(ro *database.ReadOnly, since time.Time) (Status, error) {
	var st Status
	var failing []Failing
	var limits quota.Notes
	var notes encryption.Notes
	err := ro.Snapshot(func(q database.DB) error {
		var err error
		if st.DirtyFiles, st.DirtyBytes, st.LostFiles, err = tally(q); err != nil {
			return err
		}
		if st.Waiting, err = upload.WaitingIn(q); err != nil {
			return err
		}
		if failing, err = failingIn(q); err != nil {
			return err
		}
		if err := readTimes(q, &st, since); err != nil {
			return err
		}
		if limits, err = quota.ReadNotes(q); err != nil {
			return err
		}
		notes, err = encryption.ReadNotes(q)
		return err
	})
	if err != nil {
		return st, err
	}
	st.UploadsRefused, st.LoginNeeded = limits.UploadsRefused, limits.LoginNeeded
	st.DownloadRefused, st.RefusedPath = limits.DownloadRefused, pathIf(ro, limits.RefusedID)
	st.AbuseRefused, st.AbusivePath = limits.AbuseRefused, pathIf(ro, limits.AbusiveID)
	st.CacheLimit, st.CacheLimitBy = limits.CacheLimit, limits.CacheLimitBy
	st.SealRefused, st.SealUnmarked, st.SealInside = notes.Times[0], notes.Times[1], notes.Times[2]
	st.SealedPath, st.UnmarkedPath, st.InsidePath = pathIf(ro, notes.IDs[0]), pathIf(ro, notes.IDs[1]),
		pathIf(ro, notes.IDs[2])
	st.SealLeft, st.DriveSealed = notes.Left, notes.DriveSealed
	st.CannotSeal, st.SealedOutside = pathsOf(ro, notes.CannotSeal), pathsOf(ro, notes.SealedOutside)
	if st.Failing, err = withPaths(ro, failing); err != nil {
		return Status{}, err
	}
	return st, nil
}

func withPaths(ro *database.ReadOnly, failing []Failing) ([]Failing, error) {
	var out []Failing
	for _, f := range failing {
		it, err := ro.ByIno(f.Ino)
		switch {
		case errors.Is(err, database.ErrNotFound):
			continue
		case err != nil:
			return nil, fmt.Errorf("status: %w", err)
		}
		f.Path = pathOr(ro, it.ID, it.Name)
		out = append(out, f)
	}
	return out, nil
}

func pathsOf(ro *database.ReadOnly, ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, pathOr(ro, id, id))
	}
	return out
}

func pathIf(ro *database.ReadOnly, id string) string {
	if id == "" {
		return ""
	}
	return pathOr(ro, id, id)
}

func pathOr(ro *database.ReadOnly, id, fallback string) string {
	if p, err := ro.Path(id); err == nil {
		return p
	}
	return fallback
}
