package conflicts

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

func (s settling) report(t *testing.T) (stored.Item, []byte) {
	t.Helper()
	it := s.fromDrive(t, []string{"Reports", "2026"}, "a.odt", randomBytes(64<<10, 400))
	local := s.edited(t, it, 8192, randomBytes(4096, 401))
	return itemOf(t, s.store, it.ID), local
}

func TestNoteTellsWhereAConflictCameFrom(t *testing.T) {
	s := settle(t, t.TempDir(), newDrive(), nil)
	it, local := s.report(t)
	s.d.put(it.ID, it.Name, it.Parent, []byte("theirs"))
	if _, _, err := s.Resolve(context.Background(), it); err != nil {
		t.Fatal(err)
	}
	_, text := s.shelvedOne(t, "a.odt", local)
	for _, want := range []string{"Was in Drive: My Drive/Reports/2026/a.odt\n",
		"Moved here: " + time.Now().Local().Format("2006-01-02"),
		"Reason: " + "the file was changed here, and meanwhile another version of it appeared in Drive"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the note says %q, want it to tell %q", text, want)
		}
	}
}

func (s settling) newHere(t *testing.T, name string, content []byte) stored.Item {
	t.Helper()
	return s.newIn(t, "root", name, content)
}

func (s settling) newIn(t *testing.T, parent, name string, content []byte) stored.Item {
	t.Helper()
	if err := filetree.New(s.store).AddIDs([]string{"id-" + name}); err != nil {
		t.Fatal(err)
	}
	it, err := filetree.Create(s.store.Visible(), stored.Item{Kind: drivekinds.KindFile, Name: name, Parent: parent,
		Mtime: time.Now(), Ctime: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.local.CreateLocal(it.ID); err != nil {
		t.Fatal(err)
	}
	s.write(t, it, 0, content)
	return itemOf(t, s.store, it.ID)
}

var errBadRequest = errors.New("googleapi: Error 400: Bad Request")

func TestNoteTellsWhatDriveAnsweredToAChangeItUndid(t *testing.T) {
	s := settle(t, t.TempDir(), newDrive(), nil)
	bad := randomBytes(5000, 430)
	it := s.newHere(t, "bad.txt", bad)
	if err := s.Undo.Revert(context.Background(), it.Ino, nil, 1, errBadRequest); err != nil {
		t.Fatal(err)
	}
	_, text := s.shelvedOne(t, "bad.txt", bad)
	if !strings.Contains(text, "Was in Drive: My Drive/bad.txt\n") || !strings.Contains(text,
		"Reason: Drive did not accept the creation of the file: ") || !strings.Contains(text, "400") {
		t.Fatalf("the note says %q, want the path and Drive's answer", text)
	}
}

func killedAfter(step string) (fault func(string) error, killed func() bool) {
	var mu sync.Mutex
	dead := false
	return func(at string) error {
			mu.Lock()
			defer mu.Unlock()
			dead = dead || at == step
			if dead {
				return errors.New("killed")
			}
			return nil
		}, func() bool {
			mu.Lock()
			defer mu.Unlock()
			return dead
		}
}

func TestKillAfterAnyStepOfAMoveIntoLostAndFoundLosesNothing(t *testing.T) {
	for _, step := range lostfound.ShelveSteps() {
		t.Run(step, func(t *testing.T) {
			dir, d := t.TempDir(), newDrive()
			fault, killed := killedAfter(step)
			s := settle(t, dir, d, fault)
			it, local := s.report(t)
			theirs := d.put(it.ID, it.Name, it.Parent, randomBytes(10000, 403))
			s.resolveKilled(t, it)
			if !killed() {
				t.Fatal("scenario not built: the move did not reach the step")
			}
			s = restarted(t, s, dir)
			if _, _, err := s.Resolve(context.Background(), itemOf(t, s.store, it.ID)); err != nil {
				t.Fatal(err)
			}
			if now := itemOf(t, s.store, it.ID); now.Dirty || now.MD5 != theirs.MD5 || now.Name != "a.odt" {
				t.Fatalf("under its own name the file is dirty %v, named %q, with the md5 %s, want Drive's %s",
					now.Dirty, now.Name, now.MD5, theirs.MD5)
			}
			requireLocalApart(t, s, it, local)
		})
	}
}

func (s settling) resolveKilled(t *testing.T, it stored.Item) {
	t.Helper()
	if _, _, err := s.Resolve(context.Background(), it); err == nil {
		t.Fatal("the look at the file went through the kill")
	}
}

func requireLocalApart(t *testing.T, s settling, it stored.Item, local []byte) {
	t.Helper()
	lost, _ := s.shelvedOne(t, it.Name, local)
	if left, err := lostfound.Unfinished(s.store); err != nil || len(left) != 0 {
		t.Fatalf("moves are left unfinished: %v %v", left, err)
	}
	mine, err := os.Stat(s.cache.Path(lost.ID))
	if err != nil {
		t.Fatal(err)
	}
	if drives, err := os.Stat(s.cache.Path(it.ID)); err == nil && os.SameFile(mine, drives) {
		t.Fatal("the cache holds the local version under the fileId of Drive's version too")
	}
}

func TestKillAfterTheMoveOfAFileDriveNeverTookLosesNothing(t *testing.T) {
	dir, d := t.TempDir(), newDrive()
	fault, killed := killedAfter(lostfound.ShelveSteps()[2])
	s := settle(t, dir, d, fault)
	bad := randomBytes(5000, 404)
	it := s.newHere(t, "bad.txt", bad)
	_ = s.Undo.Revert(context.Background(), it.Ino, nil, 1, errBadRequest)
	if !killed() {
		t.Fatal("scenario not built: the move did not reach the step")
	}
	s = restarted(t, s, dir)
	if _, err := s.store.Lookup("root", "bad.txt"); !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("the root still holds bad.txt: %v", err)
	}
	s.shelvedOne(t, "bad.txt", bad)
}

func (s settling) trashedHere(t *testing.T, it stored.Item) stored.Item {
	t.Helper()
	s.edited(t, it, 100, []byte("edit"))
	if err := s.shown.Local(func(v database.Visible) error { return filetree.Trash(v, it.Ino) }, it); err != nil {
		t.Fatal(err)
	}
	s.edits.Keeper.Recounted(it.Ino)
	return itemOf(t, s.store, it.ID)
}

func TestKillAfterGivingWayToDriveLeavesTheFileReadable(t *testing.T) {
	dir, d := t.TempDir(), newDrive()
	fault, killed := killedAfter(TakeRemoteStep)
	s := settle(t, dir, d, fault)
	it := s.trashedHere(t, s.fromDrive(t, nil, "f.bin", randomBytes(64<<10, 1450)))
	theirs := d.put(it.ID, it.Name, it.Parent, randomBytes(32<<10, 1451))
	s.resolveKilled(t, it)
	if !killed() {
		t.Fatal("scenario not built: the giving way did not reach the step")
	}
	s = restarted(t, s, dir)
	now := itemOf(t, s.store, it.ID)
	if now.Dirty || now.Trashed || now.ContentLocal() || now.MD5 != theirs.MD5 || opsOf(t, s.store, now.Ino) != 0 {
		t.Fatalf("after the start the file is %+v with %d operations, want Drive's version, clean", now,
			opsOf(t, s.store, now.Ino))
	}

	if pieces, err := s.store.Content().Pieces(now.Ino); err != nil || len(pieces) != 0 {
		t.Fatalf("after the start the cache counts %v of the file as cached: %v", pieces, err)
	}
}

func (s settling) listen(t *testing.T) func(ino stored.Ino) bool {
	t.Helper()
	var mu sync.Mutex
	var pages []uint64
	s.shown.Listen()
	go func() {
		for {
			told, ok := s.shown.Next()
			if !ok {
				return
			}
			mu.Lock()
			for _, n := range told.Notes {
				if n.Kind == kernelview.Content {
					pages = append(pages, n.Ino)
				}
			}
			mu.Unlock()
			told.Done()
		}
	}()
	return func(ino stored.Ino) bool {
		mu.Lock()
		defer mu.Unlock()
		return slices.Contains(pages, uint64(ino))
	}
}

func TestGivingWayThatFailsAfterTheRowDropsTheKernelsPages(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDrive()
		fault, killed := killedAfter(TakeRemoteStep)
		s := settle(t, t.TempDir(), d, fault)
		it := s.trashedHere(t, s.fromDrive(t, nil, "f.bin", randomBytes(64<<10, 1550)))
		d.put(it.ID, it.Name, it.Parent, randomBytes(32<<10, 1551))
		dropped := s.listen(t)
		s.resolveKilled(t, it)
		if !killed() {
			t.Fatal("scenario not built: the giving way did not reach the step")
		}
		synctest.Wait()
		if !dropped(it.Ino) {
			t.Fatal("the kernel was not told to drop the pages of the local content")
		}
	})
}

func TestNestedEmptyFoldersUnderAFolderGoneFromDriveAreForgotten(t *testing.T) {
	s := settle(t, t.TempDir(), newDrive(), nil)
	top := s.fromDrive(t, []string{"A"}, "f.txt", []byte("x"))
	outer := madeHere(t, s.store, stored.Item{Kind: drivekinds.KindDir, Mime: "application/vnd.google-apps.folder",
		Name: "new1", Parent: top.Parent})
	inner := madeHere(t, s.store, stored.Item{Kind: drivekinds.KindDir, Mime: "application/vnd.google-apps.folder",
		Name: "new2", Parent: outer.ID})
	applied, err := s.store.Visible().ApplyChanges([]stored.Change{{ID: top.Parent, Removed: true}}, "t1", keepLocal{})
	if err != nil {
		t.Fatal(err)
	}
	s.ResolveChanged(context.Background(), applied, nil, nil)
	for name, ino := range map[string]stored.Ino{"A/new1": outer.Ino, "A/new1/new2": inner.Ino} {
		if _, err := s.store.ByIno(ino); !errors.Is(err, database.ErrNotFound) {
			t.Fatalf("the empty folder %s made here stays after its folder went from Drive: %v", name, err)
		}
	}
}
