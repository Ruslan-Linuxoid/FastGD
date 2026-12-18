package reseal

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

func FirstPoll(store *database.Store, ready bool, fieldsMark string, readRoot func() error) (bool, error) {
	read, err := statekeys.ReadWith(store.Read(), fieldsMark)
	if err != nil || ready || !read {
		return false, err
	}
	return true, readRoot()
}

func Judged(marked int, ready, marksRead bool) bool {
	return marked > 0 && (ready || marksRead)
}
