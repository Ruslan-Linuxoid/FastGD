package contentsource

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func TestADownloadOfAFileWhoseRowCannotBeReadFails(t *testing.T) {
	t.Parallel()
	db, err := database.Open(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	s := New(Options{Store: db})
	took := func([]byte) error { t.Fatal("bytes reached the cache"); return nil }
	if err := s.Download(context.Background(), "f", "", 0, 1, took); err == nil {
		t.Error("the download went through")
	}
	if err := s.Revision(context.Background(), "f", "r", 0, 1, took); err == nil {
		t.Error("the download of a revision went through")
	}
}
