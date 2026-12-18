package conflicts

import (
	"errors"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

func shelved(t *testing.T, s *database.Store, note bool) (stored.Item, lostfound.Shelved) {
	t.Helper()
	it, err := filetree.Create(s.Visible(), stored.Item{Kind: drivekinds.KindFile, Name: "a.txt", Parent: "root"})
	if err != nil {
		t.Fatal(err)
	}
	var n *lostfound.Note
	if note {
		n = &lostfound.Note{ID: "note", Name: "a (note).txt", Size: 1}
	}
	sh, err := lostfound.MoveIn(s.Visible(), it, "", []string{"docs"}, "a (conflict).txt", nil, n, time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(sh.Dirs) != 2 || !sh.Lost.Lost || (sh.Note.Ino != 0) != note {
		t.Fatalf("scenario not built: the move left %+v", sh)
	}
	return it, sh
}

func opsOf(t *testing.T, s *database.Store, ino stored.Ino) int {
	t.Helper()
	var n int
	if err := s.Read().QueryRow(`SELECT count(*) FROM ops WHERE ino = ?`, ino).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func requireEmptiedFoldersGone(t *testing.T, s *database.Store, v database.Visible, sh lostfound.Shelved) {
	t.Helper()
	for _, dir := range sh.Dirs {
		if _, err := s.ByIno(dir.Ino); !errors.Is(err, database.ErrNotFound) {
			t.Fatalf("the emptied folder %q of Lost and Found is still there: %v", dir.Name, err)
		}
	}
	gone := v.Pruned()
	if len(gone) != 2 || gone[0] != (stored.Gone{Parent: sh.Dirs[0].Ino, Name: "docs"}) ||
		gone[1] != (stored.Gone{Parent: stored.RootIno, Name: drivekinds.LostName}) {
		t.Fatalf("the names noted as gone are %+v", gone)
	}
}

func TestRenameOutOfLostAndFoundLeavesItWhole(t *testing.T) {
	t.Parallel()
	s := storeWith(t)
	it, sh := shelved(t, s, false)
	requireLostAndFoundKeepsToItself(t, it, stored.Item{ID: "root"}, sh)
	v := s.Visible()
	if err := Rename(v, sh.Lost, filetree.Key("root"), "back.txt", nil); err != nil {
		t.Fatal(err)
	}
	now, err := s.ByIno(it.Ino)
	if err != nil || now.Lost || now.Name != "back.txt" || now.Standing() != stored.ToCreate {
		t.Fatalf("after the rename the item is %+v: %v", now, err)
	}
	if n := opsOf(t, s, it.Ino); n != 1 {
		t.Fatalf("the item taken out has %d operations, want its create", n)
	}
	requireEmptiedFoldersGone(t, s, v, sh)
}

func requireLostAndFoundKeepsToItself(t *testing.T, it, root stored.Item, sh lostfound.Shelved) {
	t.Helper()
	if err := lostfound.MayMove(sh.Lost, sh.Dirs[1], sh.Dirs[1]); err != nil {
		t.Fatalf("a rename inside Lost and Found is refused: %v", err)
	}
	for what, err := range map[string]error{
		"a move into Lost and Found": lostfound.MayMove(it, root, sh.Dirs[1]),
		"a rename of Lost and Found": lostfound.MayMove(sh.Dirs[0], root, root),
		"a create in Lost and Found": lostfound.MayCreateIn(sh.Dirs[1]),
	} {
		if !errors.Is(err, lostfound.ErrLostOnly) {
			t.Fatalf("%s got %v", what, err)
		}
	}
}

func TestACopyInLostAndFoundIsNoReseal(t *testing.T) {
	t.Parallel()
	s := storeWith(t)
	it, err := filetree.Create(s.Visible(), stored.Item{Kind: drivekinds.KindFile, Name: "a.txt", Parent: "root"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.InTx("a reseal alone", func(tx database.Tx) error {
		_, err := tx.Exec(`UPDATE items SET reseal_only = 1 WHERE ino = ?`, it.Ino)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	sh, err := lostfound.MoveIn(s.Visible(), itemOf(t, s, it.ID), "", nil, "a (conflict).txt", nil, nil, time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}
	if lost, err := s.ByIno(sh.Lost.Ino); err != nil || lost.ResealOnly {
		t.Fatalf("the copy in Lost and Found is %+v, %v; want it no reseal alone", lost, err)
	}
}

func TestReplaceOutOfLostAndFoundLeavesItWhole(t *testing.T) {
	t.Parallel()
	s := storeWith(t, stored.Item{ID: "theirs", Kind: drivekinds.KindFile, Mime: "text/plain", Name: "b.txt",
		Parent: "root", RName: "b.txt", RParent: "root"})
	it, sh := shelved(t, s, false)
	v := s.Visible()
	if err := Replace(v, sh.Lost, itemOf(t, s, "theirs").Ino, filetree.Key("root"), "b.txt", nil); err != nil {
		t.Fatal(err)
	}
	if now, err := s.ByIno(it.Ino); err != nil || now.Lost || now.Name != "b.txt" {
		t.Fatalf("after the replace the item is %+v: %v", now, err)
	}
	if theirs := itemOf(t, s, "theirs"); !theirs.Trashed {
		t.Fatal("the file replaced is not in the trash")
	}
	requireEmptiedFoldersGone(t, s, v, sh)
}

func TestSwapOutOfLostAndFoundPrunesTheFoldersItLeft(t *testing.T) {
	t.Parallel()
	s := storeWith(t, stored.Item{ID: "theirs", Kind: drivekinds.KindFile, Mime: "text/plain", Name: "b.txt",
		Parent: "root", RName: "b.txt", RParent: "root", RExists: true})
	it, sh := shelved(t, s, false)
	v := s.Visible()
	if err := Swap(v, sh.Lost, itemOf(t, s, "theirs"), filetree.Key("root"), "b.txt"); err != nil {
		t.Fatal(err)
	}
	if now, err := s.ByIno(it.Ino); err != nil || now.Lost || now.ID != "theirs" {
		t.Fatalf("after the swap the item is %+v: %v", now, err)
	}
	for _, dir := range sh.Dirs {
		if _, err := s.ByIno(dir.Ino); !errors.Is(err, database.ErrNotFound) {
			t.Fatalf("the emptied folder %q of Lost and Found is still there: %v", dir.Name, err)
		}
	}
}

func TestForgetOfAFileOfLostAndFoundTakesItsNoteAndFolders(t *testing.T) {
	t.Parallel()
	s := storeWith(t)
	it, sh := shelved(t, s, true)
	forgot := func(ino stored.Ino) {
		t.Helper()
		gone := false
		err := filetree.Change(s.Visible(), "forget", func(o filetree.Ops) (err error) {
			gone, err = forget(o, ino)
			return err
		})
		if err != nil || !gone {
			t.Fatalf("the forget of an item that never reached Drive gave %v, %v", gone, err)
		}
	}
	forgot(it.Ino)
	note, err := s.ByIno(sh.Note.Ino)
	if err != nil || !note.Trashed {
		t.Fatalf("the note of the forgotten file is %+v: %v, want it in the trash", note, err)
	}

	if _, err := s.ByIno(sh.Dirs[1].Ino); err != nil {
		t.Fatalf("the folder of the note went before the note: %v", err)
	}
	forgot(note.Ino)
	for _, dir := range sh.Dirs {
		if _, err := s.ByIno(dir.Ino); !errors.Is(err, database.ErrNotFound) {
			t.Fatalf("the emptied folder %q of Lost and Found is still there: %v", dir.Name, err)
		}
	}
}

func staleGroups(t *testing.T, s *database.Store) []string {
	t.Helper()
	rows, err := s.Read().Query(`SELECT id, dname FROM items WHERE id NOT IN (?, ?, ?)`, drivekinds.TopID,
		drivekinds.SharedWithMeID, drivekinds.SharedDrivesID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	stored := map[string]string{}
	for rows.Next() {
		var id, dname string
		if err := rows.Scan(&id, &dname); err != nil {
			t.Fatal(err)
		}
		stored[id] = dname
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	var out []string
	for id, dname := range stored {
		if it := itemOf(t, s, id); dname != it.GroupName() {
			out = append(out, it.Name+" stored as "+dname)
		}
	}
	return out
}

func requireGroupsKept(t *testing.T, s *database.Store, after string) {
	t.Helper()
	if stale := staleGroups(t, s); len(stale) != 0 {
		t.Fatalf("after %s: %q", after, stale)
	}
}

func TestEveryWriteOfANameKeepsTheNameOfTheGroup(t *testing.T) {
	t.Parallel()
	s := storeWith(t,
		stored.Item{ID: "doc", Kind: drivekinds.KindDoc, Mime: "application/vnd.google-apps.document", Name: "Report",
			Parent: "root", RName: "Report", RParent: "root"},
		stored.Item{ID: "f1", Kind: drivekinds.KindFile, Mime: "text/plain", Name: "a/b.txt", Parent: "root",
			RName: "a/b.txt", RParent: "root"})
	requireGroupsKept(t, s, "a load from Drive")
	v := s.Visible()
	var made stored.Item
	steps := []struct {
		what string
		do   func() error
	}{
		{"a rename", func() error { return Rename(v, itemOf(t, s, "doc"), filetree.Key("root"), "Plan", nil) }},
		{"taking Drive's name", func() error { return remoteName(v, itemOf(t, s, "doc"), "Theirs", "root") }},
		{"a create", func() (err error) {
			made, err = filetree.Create(v, stored.Item{Kind: drivekinds.KindFile, Name: "new: file.txt", Parent: "root"})
			return err
		}},
		{"a rename over another item", func() error {
			other, err := filetree.Create(v, stored.Item{Kind: drivekinds.KindFile, Name: "tmp", Parent: "root"})
			if err != nil {
				return err
			}
			return Replace(v, other, itemOf(t, s, "f1").Ino, filetree.Key("root"), "a/b.txt", nil)
		}},
		{"a move into Lost and Found", func() error {
			_, err := lostfound.MoveIn(v, made, "", []string{"dir: one"}, "new (conflict).txt", nil, nil, time.Unix(100, 0))
			return err
		}},
	}
	for _, st := range steps {
		if err := st.do(); err != nil {
			t.Fatalf("%s: %v", st.what, err)
		}
		requireGroupsKept(t, s, st.what)
	}
}
