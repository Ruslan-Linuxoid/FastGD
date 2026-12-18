//go:build testhooks

package filesystem_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func TestACoreWithNoQueueDoesNotOpen(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store, err := database.Open(filepath.Join(dir, "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := filesystem.Open(t.Context(), filesystem.Options{CacheDir: dir}, store); err == nil ||
		!strings.Contains(err.Error(), "no action queue") {
		t.Fatalf("a core with no queue opened with %v, want it refused", err)
	}
}
