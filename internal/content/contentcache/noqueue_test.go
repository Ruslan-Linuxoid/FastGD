package contentcache

import (
	"strings"
	"testing"
)

func TestACacheWithNoQueueDoesNotOpen(t *testing.T) {
	t.Parallel()
	if _, err := New(Options{Dir: t.TempDir()}); err == nil || !strings.Contains(err.Error(), "no action queue") {
		t.Fatalf("a cache with no queue opened with %v, want it refused", err)
	}
}
