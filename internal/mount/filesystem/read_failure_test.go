package filesystem

import (
	"bytes"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func TestAFailedReadAnswersEIOWithItsCauseInTheLog(t *testing.T) {
	t.Parallel()
	db, err := database.Open(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	f := &FS{state: &state{store: store{db: db}, log: slog.New(slog.NewTextHandler(&log, nil))}}
	newParts(f)
	if _, err := f.FolderAt("a/b"); !errors.Is(err, syscall.EIO) {
		t.Errorf("FolderAt over a closed database: %v, want EIO", err)
	}
	if _, err := f.Names.under("a", "b"); !errors.Is(err, syscall.EIO) {
		t.Errorf("under over a closed database: %v, want EIO", err)
	}
	for _, what := range []string{"find a folder of the mount", "read a folder above the destination"} {
		if strings.Count(log.String(), what) != 1 || !strings.Contains(log.String(), "closed") {
			t.Errorf("the log tells of %q:\n%s", what, log.String())
		}
	}
}
