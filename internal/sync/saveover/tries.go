package saveover

import (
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
) {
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
		s, _ := store.ByIno(src)
		over, _ := store.ByIno(waits[src])
		log.Warn("a file renamed over another waits to become its content: Drive holds neither the rename nor "+
			"the content",
			"name", s.Name, "over", over.Name, "id", over.ID, "tries", n, "why", reason)
	}
}
