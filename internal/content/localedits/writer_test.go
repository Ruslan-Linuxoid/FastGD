//go:build testhooks

package localedits

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
)

func TestWritesNeedNoTransactionEach(t *testing.T) {
	k := open(t)
	it := k.opened(t, "f.txt")
	if !it.Dirty {
		t.Fatal("a new file is not dirty in the database before its first write")
	}
	k.write(t, it.Ino, 0, "abc")
	k.write(t, it.Ino, 3, "def")
	if now := k.item(t, it.Ino); now.Size != 0 {
		t.Fatalf("a write reached the database: size %d", now.Size)
	}
	if size, _, _ := k.Keeper.Seen(it.Ino); size != 6 {
		t.Fatalf("the state shows size %d while writing", size)
	}
	k.Changes.CloseWriter(it.Ino)
	if now := k.item(t, it.Ino); now.Size != 6 {
		t.Fatalf("close left size %d in the database", now.Size)
	}
}

func TestFsyncSavesTheFileState(t *testing.T) {
	k := open(t)
	it := k.opened(t, "f.txt")
	k.write(t, it.Ino, 0, "12345")
	if err := k.Changes.Sync(k.item(t, it.Ino)); err != nil {
		t.Fatal(err)
	}
	if now := k.item(t, it.Ino); now.Size != 5 || now.Gen == 0 {
		t.Fatalf("after fsync the database has size %d, generation %d", now.Size, now.Gen)
	}
}

func TestWriteAfterAnUploadOfAnOpenFileMarksDirtyAgain(t *testing.T) {
	k := open(t)
	it := k.opened(t, "log.txt")
	k.write(t, it.Ino, 0, "one ")
	if err := k.Changes.Sync(k.item(t, it.Ino)); err != nil {
		t.Fatal(err)
	}
	if out := k.uploaded(t, k.item(t, it.Ino)); out != outCleaned || k.item(t, it.Ino).Dirty {
		t.Fatalf("the upload of an open file that was synced ended as %v", out)
	}
	k.write(t, it.Ino, 4, "two")
	if !k.item(t, it.Ino).Dirty {
		t.Fatal("a write to the clean file did not mark it dirty in the database first")
	}
	k.Changes.CloseWriter(it.Ino)
	if got := k.whole(t, it.Ino); string(got) != "one two" {
		t.Fatalf("the file reads %q", got)
	}
}

func TestFsyncAfterTheUploadFlushesNothing(t *testing.T) {
	k := open(t)
	var flushes atomic.Int64
	k.BeforeFlush(func(string) error {
		flushes.Add(1)
		return nil
	})
	it := k.created(t, "id-f", "f.txt", []byte("written"))
	if err := k.Persist(it); err != nil {
		t.Fatal(err)
	}
	if out := k.uploaded(t, k.item(t, it.Ino)); out != outCleaned {
		t.Fatalf("scenario not built: the upload ended as %v", out)
	}
	k.Changes.AddWriter(k.item(t, it.Ino))
	before := flushes.Load()
	if err := k.Changes.Sync(k.item(t, it.Ino)); err != nil {
		t.Fatal(err)
	}
	if after := flushes.Load(); after != before {
		t.Fatalf("the fsync of a clean file flushed %d more times", after-before)
	}
}

func TestFsyncHoldsNoLockWhileItFlushes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k := open(t)
		it := k.opened(t, "f.bin")
		k.write(t, it.Ino, 0, "data")
		flushing, goOn := make(chan struct{}), make(chan struct{})
		k.BeforeFlush(func(string) error {
			close(flushing)
			<-goOn
			return nil
		})
		done := make(chan error, 1)
		go func() { done <- k.Changes.Sync(k.item(t, it.Ino)) }()
		<-flushing
		var seen atomic.Int64
		go func() {
			size, _, _ := k.Keeper.Seen(it.Ino)
			seen.Store(size)
		}()
		synctest.Wait()
		if got := seen.Load(); got != 4 {
			close(goOn)
			t.Fatalf("during the flush the size of the file is %d, want 4 at once", got)
		}
		k.write(t, it.Ino, 4, "more")
		close(goOn)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if now := k.item(t, it.Ino); now.Size != 8 {
			t.Fatalf("after the fsync the database holds the size %d", now.Size)
		}
	})
}
