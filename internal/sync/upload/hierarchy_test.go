package upload_test

import (
	"strings"
	"testing"
	"time"
)

func TestAFolderTooDeepForDriveStaysHere(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		s.emu.Limits.SetHierarchyLimits(0, 2)
		s.mkdir("", "a")
		s.mkdir("a", "b")
		s.mkdir("a/b", "c")
		for range 3 {
			s.clock.Advance(time.Minute)
			s.round()
		}
		s.inDrive("a", "b")
		if _, ok := s.emu.ByPath("a", "b", "c"); ok {
			t.Fatal("Drive holds a folder deeper than its levels go")
		}
		c := s.tried(s.item("a/b/c").Ino)
		if c.Attempts == 0 || !strings.Contains(c.LastError, "myDriveHierarchyDepthLimitExceeded") ||
			!c.NextTry.After(s.clock.Now()) {
			t.Fatalf("the folder too deep has %d attempts, the error %q and the next try at %v", c.Attempts,
				c.LastError, c.NextTry)
		}
	})
}
