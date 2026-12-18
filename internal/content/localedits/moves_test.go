//go:build testhooks

package localedits

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func TestAFileCleanByTheMoveStays(t *testing.T) {
	t.Parallel()
	k := open(t)
	it := k.created(t, "1abc", "f.bin", []byte("content"))
	if out := k.uploaded(t, it); out != outCleaned {
		t.Fatalf("the upload ended as %v, want the file clean", out)
	}
	moved, err := k.Recorder.Shelve(t.Context(), it, false,
		func(stored.Item, func(func() error) error) (stored.Item, error) {
			t.Error("a clean file was moved")
			return stored.Item{}, nil
		})
	if err != nil || moved {
		t.Fatalf("the shelve of a clean file reported moved %v, %v", moved, err)
	}
}

func TestLinkIDDropsTheSecondNameWhenTheRebindFails(t *testing.T) {
	t.Parallel()
	k := open(t)
	it := k.created(t, "1abc", "f.bin", []byte("content"))
	err := k.Recorder.LinkID(it, "2def", func() error { return errRows })
	if !errors.Is(err, errRows) {
		t.Fatalf("the link ended with %v, want the error of the rebind", err)
	}
	if _, err := os.Stat(k.clean.Path("2def")); err == nil {
		t.Fatal("the content keeps the name of the fileId the database did not take")
	}
}

func TestThePollWaitsForTheRowsOfASwap(t *testing.T) {
	t.Parallel()
	k := open(t)
	src := k.created(t, "1abc", "new.bin", []byte("new content"))
	target := k.fromDrive(t, &inDrive{id: "2def", content: []byte("old content")})
	held := false
	_, _, err := k.Recorder.Swap(context.Background(), src, target, true, func(stored.Ino) bool { return false },
		func(stored.Item, stored.Item) error {
			apply, _, taken := k.q.Victim(actionqueue.Apply, []actionqueue.Object{actionqueue.File(uint64(target.Ino))})
			if taken {
				apply.Done()
			} else {
				held = true
			}
			return errRows
		})
	if !errors.Is(err, errRows) {
		t.Fatalf("the swap ended with %v, want the error of its rows", err)
	}
	if !held {
		t.Fatal("an application of a poll could take the target while the rows of the swap changed")
	}
}

var errRows = errors.New("the rows did not change")

func TestFsyncWhileTheFileTakesItsFileID(t *testing.T) {
	t.Parallel()
	k := open(t)
	it := k.opened(t, "f.bin")
	if !drivekinds.IsLocalKey(it.ID) {
		t.Fatalf("scenario not built: a file made here is under %q", it.ID)
	}
	k.write(t, it.Ino, 0, strings.Repeat("x", 5000))
	entered, goOn := make(chan struct{}), make(chan struct{})
	first := true
	k.BeforeFlush(func(string) error {
		if first {
			first = false
			close(entered)
			<-goOn
		}
		return nil
	})
	done := make(chan error, 1)
	go func() { done <- k.Changes.Sync(k.item(t, it.Ino)) }()
	<-entered
	const id = "2def"

	rebind := func() error {
		return k.store.InTx("give a fileId", func(tx database.Tx) error {
			_, err := tx.Exec(`UPDATE items SET id = ? WHERE id = ?`, id, it.ID)
			return err
		})
	}
	if err := k.Recorder.LinkID(it, id, rebind); err != nil {
		t.Fatal(err)
	}
	if err := k.local.UnlinkLocal(it.Ino, it.ID); err != nil {
		t.Fatal(err)
	}
	close(goOn)
	if err := <-done; err != nil {
		t.Fatalf("fsync of a file that took its fileId meanwhile: %v", err)
	}
}
