package watch

import (
	"fmt"
	"log/slog"
	"time"
)

const BackupEvery = 10 * time.Minute

type refusedFolders struct {
	seen  map[string]bool
	log   *slog.Logger
	every time.Duration
}

func (f refusedFolders) tell(r Place, rel string, err error) {
	key := r.Name + "\x00" + rel
	if f.seen[key] {
		return
	}
	f.seen[key] = true
	f.log.Warn(fmt.Sprintf("%s: the folder %s is not watched: %v, uid %d; once it is yours, it goes to Drive "+
		"with the pass every %v", r.Name, rel, err, r.UID, f.every))
}
