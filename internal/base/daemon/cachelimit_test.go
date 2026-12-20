package daemon

import (
	"log/slog"
	"math"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
)

func TestWithoutCacheSizeTheCacheHasNoLimitOfItsOwn(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	for _, tc := range []struct{ set, want int64 }{{0, math.MaxInt64}, {20 << 30, 20 << 30}} {
		size, least, err := cacheLimit(&config.Config{CacheSize: tc.set}, log)
		if err != nil || size != tc.want || least != config.MinCacheSize {
			t.Errorf("cache_size %d: got %d, %d, %v; want %d", tc.set, size, least, err, tc.want)
		}
	}
}
