package contentcache

import (
	"sync"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestAnEvictionTheRoomOfADownloadWakesSeesThatRoomHeld(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.tune = func(o *Options) { o.Size = mib }

		kept := []File{s.put("a", randomBytes(500*kib, 251)), s.put("b", randomBytes(500*kib, 252))}
		last := s.put("last", randomBytes(64*kib, 253))
		s.start()
		for _, f := range kept {
			s.readClosed(f)
		}
		var once sync.Once
		left := make([]int64, len(kept))
		setHook(s.cache, atOnly(stepRoomTaken, func(ino stored.Ino) {
			if ino != last.Ino {
				return
			}
			once.Do(func() {
				s.cache.ev.trim()
				for i, f := range kept {
					left[i] = s.cached(f)
				}
			})
		}))
		s.readClosed(last)
		setHook(s.cache, nil)
		for i, n := range left {
			if n == 0 {
				t.Fatalf("the eviction in the download of last took file %d, while last held its room", i)
			}
		}
	})
}

func atOnly(step string, fn func(stored.Ino)) func(string, stored.Ino) {
	return func(at string, ino stored.Ino) {
		if at == step {
			fn(ino)
		}
	}
}
