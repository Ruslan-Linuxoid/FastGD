package filesystem

import (
	"bytes"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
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

	edits := &localedits.Files{Keeper: editstate.New(editstate.Options{})}
	f := &FS{state: &state{store: store{db: db}, edits: edits, log: slog.New(slog.NewTextHandler(&log, nil))}}
	newParts(f)
	if _, err := f.FolderAt("a/b"); !errors.Is(err, syscall.EIO) {
		t.Errorf("FolderAt over a closed database: %v, want EIO", err)
	}
	if _, err := f.Names.under("a", "b"); !errors.Is(err, syscall.EIO) {
		t.Errorf("under over a closed database: %v, want EIO", err)
	}
	shortcut := stored.Item{ID: "s", Parent: "d", Kind: drivekinds.KindShortcut, ShortcutTarget: "t"}
	if a, err := f.look.attr(shortcut); !errors.Is(err, syscall.EIO) {
		t.Errorf("the attributes of a shortcut over a closed database: %+v, %v; want EIO", a, err)
	}
	for _, what := range []string{"find a folder of the mount", "read a folder above the destination",
		"read the target of a shortcut"} {
		if strings.Count(log.String(), what) != 1 || !strings.Contains(log.String(), "closed") {
			t.Errorf("the log tells of %q:\n%s", what, log.String())
		}
	}
}
