package recovery_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/recovery"
)

const fileID = "1dNmsHPqoYYyr4lvnAE6Ws4_hACjP1dBF"

type taken struct {
	src  string
	it   stored.Item
	over bool
}

type port struct {
	made  []string
	taken []taken
	lost  []string
}

func (p *port) Create(dir stored.Item, name string, kind drivekinds.Kind) (stored.Item, error) {
	p.made = append(p.made, name)
	return stored.Item{ID: "made-" + name, Ino: stored.Ino(100 + len(p.made)), Kind: kind, Name: name,
		Parent: dir.ID}, nil
}

func (p *port) TakeContent(src string, it stored.Item, _ time.Time, over bool) error {
	p.taken = append(p.taken, taken{src: src, it: it, over: over})
	return nil
}

func (p *port) Lost(l lostfound.Restored) error {
	name := l.Name
	p.lost = append(p.lost, name)
	return nil
}

func tree(t *testing.T, path string, dirty bool, items ...stored.Item) *database.Store {
	t.Helper()
	s, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.SetTop("root", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.PutItems(items); err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if !dirty {
			break
		}
		err = s.InTx("changed here", func(tx database.Tx) error {
			_, err := tx.Exec(`UPDATE items SET dirty = 1, base = ?, base_tail = ? WHERE id = ?`, it.Base, it.BaseTail,
				it.ID)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func inCopy(t *testing.T, from string, it stored.Item, content []byte) string {
	t.Helper()
	tree(t, recovery.DBPath(from), true, it)
	src := contentcache.PathIn(recovery.ContentDir(from), it.ID)
	if err := os.MkdirAll(filepath.Dir(src), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return src
}

func restoreFrom(t *testing.T, from string, p recovery.Restorer) {
	t.Helper()
	store := tree(t, filepath.Join(t.TempDir(), "meta.db"), false)
	if err := store.SetState(statekeys.RestoreFrom, from); err != nil {
		t.Fatal(err)
	}
	if err := recovery.Restore(store, p, clock.NewFake(time.Unix(0, 0)), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if _, pending, err := store.GetState(statekeys.RestoreFrom); err != nil || pending {
		t.Fatalf("the restore is still pending after it ran: %v", err)
	}
}

func TestAFileOfTheCopyComesBackWhereNothingLies(t *testing.T) {
	t.Parallel()
	from := t.TempDir()
	src := inCopy(t, from, stored.Item{ID: fileID, Kind: drivekinds.KindFile, Name: "a.txt", Parent: "root", Size: 5},
		[]byte("local"))
	p := &port{}
	restoreFrom(t, from, p)
	if len(p.made) != 1 || p.made[0] != "a.txt" || len(p.taken) != 1 || p.taken[0].src != src || p.taken[0].over ||
		p.taken[0].it.Size != 5 || len(p.lost) != 0 {
		t.Fatalf("the restore made %v, gave content %+v and put %v in Lost and Found; want a.txt made with the content",
			p.made, p.taken, p.lost)
	}
}

func restoreInto(t *testing.T, from string, now ...stored.Item) *port {
	t.Helper()
	store := tree(t, filepath.Join(t.TempDir(), "meta.db"), false, now...)
	if err := store.SetState(statekeys.RestoreFrom, from); err != nil {
		t.Fatal(err)
	}
	p := &port{}
	if err := recovery.Restore(store, p, clock.NewFake(time.Unix(0, 0)), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAFileOfTheCopyComesBackOverItsVersionOfDrive(t *testing.T) {
	t.Parallel()
	from := t.TempDir()
	it := stored.Item{ID: fileID, Kind: drivekinds.KindFile, Name: "a.txt", Parent: "root", MD5: "m1", Size: 5}
	inCopy(t, from, it, []byte("local"))
	p := restoreInto(t, from, it)
	if len(p.made) != 0 || len(p.taken) != 1 || !p.taken[0].over || len(p.lost) != 0 {
		t.Fatalf("the restore made %v, gave content %+v and put %v in Lost and Found; want the content over the file",
			p.made, p.taken, p.lost)
	}
}

func TestAFileOfTheCopyUnderAnotherFileGoesToLostAndFound(t *testing.T) {
	t.Parallel()
	from := t.TempDir()
	it := stored.Item{ID: fileID, Kind: drivekinds.KindFile, Name: "a.txt", Parent: "root", MD5: "m1", Size: 5}
	inCopy(t, from, it, []byte("local"))
	other := stored.Item{ID: "1otherFileOfDriveUnderThePathXYZ", Kind: drivekinds.KindFile, Name: "a.txt",
		Parent: "root"}
	p := restoreInto(t, from, other)
	if len(p.taken) != 0 || len(p.lost) != 1 || p.lost[0] == "a.txt" {
		t.Fatalf("the restore gave content %+v and put %v in Lost and Found; want the file there under a new name",
			p.taken, p.lost)
	}
}

func TestAChangeOfTheCopyWithoutItsBaseGoesToLostAndFound(t *testing.T) {
	t.Parallel()
	from := t.TempDir()
	it := stored.Item{ID: fileID, Kind: drivekinds.KindFile, Name: "a.txt", Parent: "root", Size: 5, Base: 5,
		BaseTail: true}
	inCopy(t, from, it, []byte("local"))
	p := restoreInto(t, from)
	if len(p.made) != 0 || len(p.taken) != 0 || len(p.lost) != 1 {
		t.Fatalf("the restore made %v, gave content %+v and put %v in Lost and Found; want the file there",
			p.made, p.taken, p.lost)
	}
}
