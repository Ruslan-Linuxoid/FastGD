//go:build testhooks

package saveover_test

import (
	"errors"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/saveover"
)

var errBroken = errors.New("the disk fails the read")

func TestAWarnedTryWhoseFileCannotBeReadFails(t *testing.T) {
	t.Parallel()
	for _, failing := range []string{"src", "target"} {
		t.Run(failing, func(t *testing.T) {
			t.Parallel()
			store, err := database.Open(filepath.Join(t.TempDir(), "meta.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = store.Close() })
			if err := store.PutItems([]stored.Item{
				{ID: "src", Parent: "root", Name: "a.tmp", Kind: drivekinds.KindFile},
				{ID: "target", Parent: "root", Name: "a.txt", Kind: drivekinds.KindFile},
			}); err != nil {
				t.Fatal(err)
			}
			src, serr := store.ByID("src")
			target, terr := store.ByID("target")
			if err := errors.Join(serr, terr); err != nil {
				t.Fatal(err)
			}
			database.FailItemReads(store, func(it stored.Item) error {
				if it.ID == failing {
					return errBroken
				}
				return nil
			})
			var tries saveover.Tries
			waits := map[stored.Ino]stored.Ino{src.Ino: target.Ino}
			why := map[stored.Ino]string{src.Ino: "the upload of the target is under way"}
			log := slog.New(slog.DiscardHandler)
			for n := 1; n < saveover.WarnTries; n++ {
				if err := tries.Tried(log, store, waits, why, nil); err != nil {
					t.Fatalf("try %d, with no warning: %v", n, err)
				}
			}
			if err := tries.Tried(log, store, waits, why, nil); !errors.Is(err, errBroken) {
				t.Fatalf("try %d with the %s unread: %v, want the failure of the read", saveover.WarnTries, failing,
					err)
			}
		})
	}
}
