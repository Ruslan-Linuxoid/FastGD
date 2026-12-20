package saveover

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

const WarnTries = 3600

type Tries struct {
	mu    sync.Mutex
	tries map[stored.Ino]int
	told  map[stored.Ino]bool
}

func (t *Tries) Tried(log *slog.Logger, store *database.Store, waits map[stored.Ino]stored.Ino,
	why map[stored.Ino]string, failed map[stored.Ino]error,
) error {
	t.mu.Lock()
	had, told := t.tries, t.told
	t.tries, t.told = map[stored.Ino]int{}, map[stored.Ino]bool{}
	for src := range waits {
		if why[src] != "" || failed[src] != nil {
			t.tries[src] = had[src] + 1
		}
		t.told[src] = told[src] || failed[src] != nil
	}
	tries := t.tries
	t.mu.Unlock()
	var unread []error
	for src, err := range failed {
		if !told[src] {
			log.Warn("finish a swap: it waits on", "src", src, "target", waits[src], "err", err)
		}
	}
	for src, n := range tries {
		if n != WarnTries {
			continue
		}
		reason := why[src]
		if err := failed[src]; err != nil {
			reason = err.Error()
		}
		unread = append(unread, warnWaits(log, store, src, waits[src], n, reason))
	}
	return errors.Join(unread...)
}

func warnWaits(log *slog.Logger, store *database.Store, src, target stored.Ino, n int, reason string) error {
	s, serr := store.ByIno(src)
	over, oerr := store.ByIno(target)
	log.Warn("a file renamed over another waits to become its content: Drive holds neither the rename nor "+
		"the content",
		"src", src, "target", target, "name", s.Name, "over", over.Name, "id", over.ID, "tries", n, "why", reason)
	if err := errors.Join(serr, oerr); err != nil {
		return fmt.Errorf("read the files of a swap that waits: %w", err)
	}
	return nil
}
