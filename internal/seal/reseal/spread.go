package reseal

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

const sendOver = 60 * time.Second

func SendDelay(store *database.Store, id string, over time.Duration) (time.Duration, error) {
	m, err := machine(store)
	if err != nil {
		return 0, fmt.Errorf("read the id of this machine: %w", err)
	}
	return spread(m, id, sendSpan(over)), nil
}

func sendSpan(over time.Duration) time.Duration { return cmp.Or(over, sendOver) }

func spread(machine, id string, over time.Duration) time.Duration {
	h := fnv.New64a()
	_, _ = h.Write([]byte(machine))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(id))
	return time.Duration(h.Sum64() % uint64(over))
}
