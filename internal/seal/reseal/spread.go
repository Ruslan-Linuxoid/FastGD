package reseal

import (
	"cmp"
	"hash/fnv"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

const sendOver = 60 * time.Second

func SendDelay(store *database.Store, id string, over time.Duration) time.Duration {
	return spread(machine(store), id, sendSpan(over))
}

func sendSpan(over time.Duration) time.Duration { return cmp.Or(over, sendOver) }

func spread(machine, id string, over time.Duration) time.Duration {
	h := fnv.New64a()
	_, _ = h.Write([]byte(machine))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(id))
	return time.Duration(h.Sum64() % uint64(over))
}
