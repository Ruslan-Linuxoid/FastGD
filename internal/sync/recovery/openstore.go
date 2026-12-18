package recovery

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/databasemigrations"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stamps"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

func secureCacheDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	return nil
}

func OpenStore(dir string, now time.Time, log *slog.Logger) (*database.Store, error) {
	if err := secureCacheDir(dir); err != nil {
		return nil, err
	}

	aside, why, err := SetAside(dir, now)
	if err != nil {
		return nil, err
	}
	store, err := databasemigrations.Open(DBPath(dir))
	if errors.Is(err, database.ErrNewerSchema) {
		if merr := MarkUntrusted(dir, err.Error()); merr != nil {
			return nil, errors.Join(err, merr)
		}
		return nil, fmt.Errorf("%w: %w", ErrUntrusted, err)
	}
	if err != nil {
		return nil, err
	}
	if err := noteAside(dir, log, store, aside, why, now); err != nil {
		store.Close()
		return nil, err
	}
	return store, nil
}

func noteAside(dir string, log *slog.Logger, store *database.Store, aside, why string, setAsideAt time.Time) error {
	var err error
	if aside == "" {

		if aside, err = UnrecordedCopy(dir, store); err != nil {
			return err
		}
		why = "the reason went with the start that set it aside"
	}
	if aside == "" {
		return nil
	}
	copies := StateCopies(dir)
	log.Warn("the state was not to be trusted: it is set aside, and the daemon starts from nothing; the copies "+
		"stay until the owner removes them", "copy", aside, "why", why, "copies", len(copies))
	if err := store.SetState(statekeys.RestoreFrom, aside); err != nil {
		return err
	}
	return store.SetState(statekeys.Discarded, stamps.Of(setAsideAt, aside+": "+why))
}
