package localedits

import (
	"slices"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (k kept) due(t *testing.T, ino stored.Ino, at time.Time) bool {
	t.Helper()
	return !k.item(t, ino).UploadAfter.After(at) && !slices.Contains(k.Keeper.Busy(at, emptyIdle), ino)
}

func restarted(t *testing.T, k kept, dir string) kept {
	t.Helper()
	return restartedOver(t, k, dir, noDrive{t}, nil)
}

func restartedOver(t *testing.T, k kept, dir string, d drive, source contentcache.Source) kept {
	t.Helper()
	k.clean.Close()
	k.store.Close()
	k = openOver(t, dir, d, source, nil)
	if err := k.Recover(); err != nil {
		t.Fatal(err)
	}
	return k
}

func TestUploadGoesAtOnceAfterCloseAndAfterASyncWhileOpen(t *testing.T) {
	k := open(t)
	closed := k.opened(t, "closed.txt")
	k.write(t, closed.Ino, 0, "c")
	k.Changes.CloseWriter(closed.Ino)
	if !k.due(t, closed.Ino, time.Now()) {
		t.Fatal("a closed file is not due at once")
	}
	open := k.opened(t, "open.txt")
	k.write(t, open.Ino, 0, "o")
	later := time.Now().Add(12 * time.Hour)
	if k.due(t, open.Ino, later) {
		t.Fatal("an open file is due with what was written into it not flushed")
	}
	if err := k.Changes.Sync(k.item(t, open.Ino)); err != nil {
		t.Fatal(err)
	}
	if !k.due(t, open.Ino, time.Now()) {
		t.Fatal("an open file is not due at once after a sync")
	}
}

func TestCreatedFileWaitsForItsFirstWrite(t *testing.T) {
	k := open(t)

	it := k.opened(t, "copy.bin")
	if k.due(t, it.Ino, time.Now().Add(time.Minute)) {
		t.Fatal("an open file is due empty before its first write")
	}
	k.write(t, it.Ino, 0, "copied")
	k.Changes.CloseWriter(it.Ino)
	if !k.due(t, it.Ino, time.Now()) {
		t.Fatal("the file is not due once written and closed")
	}
	if got := k.whole(t, it.Ino); string(got) != "copied" {
		t.Fatalf("the file reads %q", got)
	}
}

func TestAnEmptyFileOpenedAgainWaitsForItsFirstWrite(t *testing.T) {
	k := open(t)
	it := k.opened(t, "again.txt")
	k.Changes.CloseWriter(it.Ino)
	if !k.due(t, it.Ino, time.Now()) {
		t.Fatal("scenario not built: the empty file closed is not due")
	}
	k.Changes.AddWriter(k.item(t, it.Ino))
	if k.due(t, it.Ino, time.Now().Add(time.Minute)) {
		t.Fatal("an empty file opened again is due before its first write")
	}
	if !k.due(t, it.Ino, time.Now().Add(emptyIdle+time.Minute)) {
		t.Fatal("an empty file opened again is held back past emptyIdle")
	}
}

func TestFileLeftOpenByAKilledRunGoesUpAtTheStart(t *testing.T) {
	dir := t.TempDir()
	k := openOver(t, dir, noDrive{t}, nil, nil)
	it := k.opened(t, "open.txt")
	k.write(t, it.Ino, 0, "written, never closed")
	if err := k.Changes.Sync(k.item(t, it.Ino)); err != nil {
		t.Fatal(err)
	}
	k = restarted(t, k, dir)
	if !k.due(t, it.Ino, time.Now()) {
		t.Fatal("after a start the file left open is not due")
	}
	if got := k.whole(t, it.Ino); string(got) != "written, never closed" {
		t.Fatalf("after a start the file reads %q", got)
	}
}

func TestDirtyFileSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	k := openOver(t, dir, noDrive{t}, nil, nil)
	it := k.opened(t, "f.txt")
	k.write(t, it.Ino, 0, "not yet closed")
	k = restarted(t, k, dir)
	if got := k.whole(t, it.Ino); string(got) != "not yet closed" {
		t.Fatalf("after restart reads %q", got)
	}
	if out := k.uploaded(t, k.item(t, it.Ino)); out != outCleaned {
		t.Fatalf("the upload after the start ended as %v", out)
	}
}
