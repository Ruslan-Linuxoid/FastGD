package database

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func stood(t *testing.T, s *Store) stored.Item {
	t.Helper()
	setRoot(t, s)
	mustPut(t, s, file("f", "root", "f.txt"))
	set := []string{`dirty = 1, meta_dirty = 1, base = 1, base_tail = 1, reseal_only = 1, upload_after = 1`}
	for _, c := range itemColumns {
		if c.drive && c.name != "mime" {
			set = append(set, c.name+" = 1")
		}
	}
	if _, err := s.w.Exec(`UPDATE items SET ` + strings.Join(set, ", ") + ` WHERE id = 'f'`); err != nil {
		t.Fatal(err)
	}
	it, err := s.ByID("f")
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func TestAShelvedFileKeepsNothingOfDrive(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	it := stood(t, s)
	if err := s.InTx("shelve", func(tx Tx) error { return tx.Shelve(it, "lost:f", "lf", "f (1).txt") }); err != nil {
		t.Fatal(err)
	}
	got, err := s.ByIno(it.Ino)
	if err != nil {
		t.Fatal(err)
	}
	want := it
	want.ID, want.Name, want.Parent, want.Lost, want.MetaDirty = "lost:f", "f (1).txt", "lf", true, false
	want.Base, want.BaseTail, want.ResealOnly, want.UploadAfter = 0, false, false, time.Time{}
	for _, c := range itemColumns {
		if c.drive && c.name != "mime" {
			reflect.ValueOf(c.at(&want)).Elem().SetZero()
		}
	}

	want.ShownAs = got.ShownAs
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the shelved file:\n%+v\nwant\n%+v", got, want)
	}
}

func TestContentBackToDriveDropsAllOfTheChange(t *testing.T) {
	t.Parallel()
	for name, back := range map[string]func(tx Tx, ino stored.Ino) error{
		"uploaded": func(tx Tx, ino stored.Ino) error {
			return tx.Uploaded(ino, stored.Remote{MD5: "m", Rev: "r", Version: 2}, stored.Sent{Name: "f.txt", Parent: "root"}, 3)
		},
		"Drive's state": Tx.TakeDrivesState,
	} {
		s := openTest(t)
		it := stood(t, s)
		if err := s.InTx(name, func(tx Tx) error { return back(tx, it.Ino) }); err != nil {
			t.Fatal(err)
		}
		got, err := s.ByIno(it.Ino)
		if err != nil {
			t.Fatal(err)
		}
		if got.Dirty || got.Base != 0 || got.BaseTail || got.ResealOnly {
			t.Errorf("%s: the change stays: dirty %v, base %d, tail %v, reseal %v", name, got.Dirty, got.Base,
				got.BaseTail, got.ResealOnly)
		}
	}
}

func TestUploadsDueAtBringsForwardOnlyTheLongerWaits(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	it := stood(t, s)
	at, past := time.Unix(0, 5), time.Unix(0, 10)
	if _, err := s.w.Exec(`INSERT INTO ops(ino, state) VALUES (?, 0)`, it.Ino); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		wait, want time.Time
	}{{time.Unix(0, 8), time.Unix(0, 8)}, {time.Unix(0, 20), at}} {
		err := s.InTx("due", func(tx Tx) error {
			if err := tx.UploadAfter(it.Ino, tc.wait); err != nil {
				return err
			}
			return tx.UploadsDueAt(at, past)
		})
		if err != nil {
			t.Fatal(err)
		}
		if got, err := s.ByIno(it.Ino); err != nil || !got.UploadAfter.Equal(tc.want) {
			t.Errorf("a wait to %v: %v, %v; want %v", tc.wait, got.UploadAfter, err, tc.want)
		}
	}
}
