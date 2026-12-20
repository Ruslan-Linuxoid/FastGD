package conflicts

import (
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestALastPathThatCannotBeReadFails(t *testing.T) {
	t.Parallel()
	store, err := database.Open(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if was, err := lastPath(store, stored.Item{ID: "f", Name: "f.txt"}); err == nil {
		t.Fatalf("the last path over a closed database is %q, want an error", was)
	}
}
