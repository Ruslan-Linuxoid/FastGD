package conflicts

import (
	"bytes"
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

var ways = map[string]bool{"from changes": true, "before the upload": false}

func (s settling) settled(t *testing.T, it stored.Item, viaPoll bool) {
	t.Helper()
	if viaPoll {
		s.polled(t, it.ID)
		return
	}
	s.uploaded(t, it.ID)
}

func (s settling) uploaded(t *testing.T, id string) {
	t.Helper()
	if it := itemOf(t, s.store, id); it.Pending() {
		if _, _, err := s.Resolve(context.Background(), it); err != nil {
			t.Fatal(err)
		}
	}
}

func (s settling) shelvedIn(t *testing.T, dir, name string, want []byte) {
	t.Helper()
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext) + " (conflict "
	for _, n := range s.names(t, lostDir+"/"+dir) {
		if strings.HasPrefix(n, stem) && strings.HasSuffix(n, ext) {
			if !bytes.Equal(s.read(t, lostDir+"/"+dir+"/"+n), want) {
				t.Fatalf("%s of Lost and Found does not hold the local version", n)
			}
			s.at(t, lostDir+"/"+dir+"/"+n+" (note).txt")
			return
		}
	}
	t.Fatalf("%s of Lost and Found holds no conflict of %s", dir, name)
}

func TestEditHereAndInDriveKeepsDrivesAndShelvesTheLocal(t *testing.T) {
	t.Parallel()
	for name, viaPoll := range ways {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := settle(t, t.TempDir(), newDrive(), nil)
			it, local := s.report(t)
			theirs := randomBytes(10000, 402)
			s.d.put(it.ID, it.Name, it.Parent, theirs)
			s.settled(t, it, viaPoll)
			if got := s.read(t, "Reports/2026/a.odt"); !bytes.Equal(got, theirs) {
				t.Fatal("the file does not read as Drive's version under its own name")
			}
			if now := s.at(t, "Reports/2026/a.odt"); now.Dirty || now.ID != it.ID {
				t.Fatalf("the file under its own name is dirty=%v with the fileId %s", now.Dirty, now.ID)
			}
			s.shelvedOne(t, "a.odt", local)
			if !s.logs.tells("why=" + lostfound.WhyChangedInDrive) {
				t.Fatal("the log of the move into Lost and Found does not tell why")
			}
			if !s.logs.tells("Reports/2026/a.odt") {
				t.Fatal("the log does not name the path of the file that went to Lost and Found")
			}
		})
	}
}

func TestEditHereAndDeletionInDriveKeepsTheDeletionAndShelvesTheLocal(t *testing.T) {
	t.Parallel()
	gone := map[string]func(d *drive, id string){"trashed": (*drive).trash, "deleted": (*drive).remove}
	for name, remove := range gone {
		for way, viaPoll := range ways {
			t.Run(name+" "+way, func(t *testing.T) {
				t.Parallel()
				s := settle(t, t.TempDir(), newDrive(), nil)
				it, local := s.report(t)
				remove(s.d, it.ID)
				s.settled(t, it, viaPoll)
				if names := s.names(t, "Reports/2026"); len(names) != 0 {
					t.Fatalf("the folder of the deleted file holds %q", names)
				}
				s.shelvedOne(t, "a.odt", local)
			})
		}
	}
}

func TestDeletionHereAndEditInDriveKeepsTheFile(t *testing.T) {
	t.Parallel()
	for way, viaPoll := range ways {
		t.Run(way, func(t *testing.T) {
			t.Parallel()
			s := settle(t, t.TempDir(), newDrive(), nil)
			it := s.trashedHere(t, s.fromDrive(t, []string{"Reports", "2026"}, "a.odt", randomBytes(64<<10, 400)))
			theirs := randomBytes(5000, 410)
			s.d.put(it.ID, it.Name, it.Parent, theirs)
			if viaPoll {
				s.polled(t, it.ID)
			}
			s.uploaded(t, it.ID)
			if got := s.read(t, "Reports/2026/a.odt"); !bytes.Equal(got, theirs) {
				t.Fatal("the file is not back with Drive's version")
			}
			if inos := s.lostInos(t); len(inos) != 0 {
				t.Fatalf("Lost and Found holds %d files", len(inos))
			}
		})
	}
}

func TestRenameHereAndInDriveKeepsDrivesName(t *testing.T) {
	t.Parallel()
	for way, viaPoll := range ways {
		t.Run(way, func(t *testing.T) {
			t.Parallel()
			s := settle(t, t.TempDir(), newDrive(), nil)
			it := s.fromDrive(t, []string{"d"}, "a.txt", []byte("x"))
			if err := s.shown.Local(func(v database.Visible) error {
				return Rename(v, it, filetree.Key(it.Parent), "mine.txt", nil)
			}, it); err != nil {
				t.Fatal(err)
			}
			s.d.put(it.ID, "theirs.txt", it.Parent, []byte("x"))
			if viaPoll {
				s.polled(t, it.ID)
			}
			s.uploaded(t, it.ID)
			if names := s.names(t, "d"); len(names) != 1 || names[0] != "theirs.txt" {
				t.Fatalf("the folder holds %q, want Drive's name", names)
			}
			if !s.logs.tells("mine.txt") {
				t.Fatal("the log does not tell of the rename that was undone")
			}
		})
	}
}

func TestFolderDeletedInDriveShelvesWhatWasNotUploaded(t *testing.T) {
	t.Parallel()
	gone := map[string]func(d *drive, id string){"trashed": (*drive).trash, "deleted": (*drive).remove}
	for name, remove := range gone {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := settle(t, t.TempDir(), newDrive(), nil)
			dirs := []string{"Project", "drafts"}
			s.fromDrive(t, dirs, "clean.txt", []byte("untouched"))
			edited := s.edited(t, s.fromDrive(t, dirs, "edited.txt", randomBytes(20000, 420)), 4096,
				randomBytes(4096, 421))
			fresh := randomBytes(3000, 422)
			s.newIn(t, "id-drafts", "new.txt", fresh)
			deepBytes := randomBytes(100, 423)
			s.newIn(t, s.dirHere(t, "id-drafts", "deep").ID, "note.txt", deepBytes)
			remove(s.d, "id-Project")
			s.polled(t, "id-Project")
			if names := s.names(t, ""); len(names) != 0 {
				t.Fatalf("My Drive holds %q", names)
			}
			s.shelvedIn(t, "Project/drafts/deep", "note.txt", deepBytes)
			s.shelvedIn(t, "Project/drafts", "edited.txt", edited)
			s.shelvedIn(t, "Project/drafts", "new.txt", fresh)
			if files, _ := s.lostFiles(t); len(files) != 3 {
				t.Fatalf("Lost and Found holds %d files, want the three not uploaded", len(files))
			}
			if !slices.Contains(s.names(t, lostDir+"/Project/drafts"), "deep") {
				t.Fatal("Lost and Found lacks the folder deep")
			}

			hidden := map[string]string{
				"trashed": `hidden=not shown in the mount: "Project" (id-Project) is in the trash`,
				"deleted": "lies in folder id-Project, which has no row",
			}[name]
			if !s.logs.tells("why="+lostfound.WhyFolderGone) || !s.logs.tells(hidden) {
				t.Fatalf("the log of the moves into Lost and Found does not tell why, and %q", hidden)
			}
		})
	}
}

func TestAnUnsyncedWriteAfterAnUnrecordedUploadStaysChangedHere(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := settle(t, dir, newDrive(), nil)
	it := s.fromDrive(t, nil, "f.bin", randomBytes(64<<10, 79))
	sent := s.edited(t, it, 8192, []byte("edit"))
	_, gen, size, _ := s.edits.Keeper.Snap(itemOf(t, s.store, it.ID))
	sum := md5Hex(sent)
	if err := s.seals.Trace(it.ID, encryption.Trace{Gen: gen, Size: size, MD5: sum, Open: size,
		OpenMD5: sum}); err != nil {
		t.Fatal(err)
	}
	s.d.put(it.ID, it.Name, it.Parent, sent)

	s.edits.Changes.AddWriter(itemOf(t, s.store, it.ID))
	if err := s.edits.Changes.Write(context.Background(), itemOf(t, s.store, it.ID), 8192, []byte("EDIT")); err != nil {
		t.Fatal(err)
	}
	local := bytes.Clone(sent)
	copy(local[8192:], "EDIT")
	s = restarted(t, s, dir)
	s.uploaded(t, it.ID)
	now := itemOf(t, s.store, it.ID)
	if !now.Dirty || now.MD5 != sum {
		t.Fatalf("after the start the file is dirty=%v over md5 %s, want changed here over the upload %s", now.Dirty,
			now.MD5, sum)
	}
	if inos := s.lostInos(t); len(inos) != 0 {
		t.Fatalf("Lost and Found holds %d files", len(inos))
	}
	if got := s.cached(t, it.ID, now.Size); !bytes.Equal(got, local) {
		t.Fatal("the file does not hold the write made before the kill")
	}
}

func TestAPollLeavesAFileAnotherSettlingHolds(t *testing.T) {
	t.Parallel()
	s := settle(t, t.TempDir(), newDrive(), nil)
	it, local := s.report(t)
	held, err := s.q.Acquire(context.Background(), false, actionqueue.Conflict, actionqueue.File(uint64(it.Ino)))
	if err != nil {
		t.Fatal(err)
	}
	s.d.put(it.ID, it.Name, it.Parent, randomBytes(10000, 403))
	s.polled(t, it.ID)
	if inos := s.lostInos(t); len(inos) != 0 {
		t.Fatal("the poll settled the file beside another settling of it")
	}
	held.Done()
	s.uploaded(t, it.ID)
	s.polled(t, it.ID)
	s.shelvedOne(t, "a.odt", local)
}
