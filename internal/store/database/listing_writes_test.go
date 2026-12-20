package database

import (
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestEachWriteOfAnItemDropsTheListing(t *testing.T) {
	t.Parallel()
	at := time.Unix(1_700_000_000, 0).UTC()
	renamed := file("a", "d", "b.txt")
	grown := file("a", "d", "a.txt")
	grown.Size = 7
	touched := file("a", "d", "a.txt")
	touched.Mtime = at
	moved := file("a", "e", "a.txt")
	inTx := func(query string, args ...any) func(*Store) error {
		return func(s *Store) error {
			return s.InTx("write", func(tx Tx) error {
				_, err := tx.Exec(query, args...)
				return err
			})
		}
	}
	put := func(it stored.Item) func(*Store) error {
		return func(s *Store) error { return s.PutItems([]stored.Item{it}) }
	}
	cases := []struct {
		name  string
		write func(*Store) error
		want  func([]stored.Entry) bool
	}{
		{"a name put", put(renamed), shows("b.txt")},
		{"a size put", put(grown), sized(7)},
		{"a time put", put(touched), timed(at)},
		{"a move put", put(moved), empty},
		{"a removal applied", func(s *Store) error {
			_, err := s.Visible().ApplyChanges([]stored.Change{{ID: "a", Removed: true}}, "t", keepNone{})
			return err
		}, empty},
		{"a name in a transaction", inTx(`UPDATE items SET name = 'b.txt' WHERE id = 'a'`), nameIs("b.txt")},
		{"a size in a transaction", inTx(`UPDATE items SET size = 7 WHERE id = 'a'`), sized(7)},
		{"a time in a transaction", inTx(`UPDATE items SET mtime = ? WHERE id = 'a'`, at.UnixNano()), timed(at)},
		{"a move in a transaction", inTx(`UPDATE items SET parent = 'e' WHERE id = 'a'`), empty},
		{"a removal in a transaction", inTx(`DELETE FROM items WHERE id = 'a'`), empty},
		{"a size out of a transaction", func(s *Store) error {
			return exec(s.w, "write", `UPDATE items SET size = 7 WHERE id = 'a'`)
		}, sized(7)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := openTest(t)
			listed(t, s)
			mustPut(t, s, dir("e", "root", "e"))
			if _, err := s.Children("d"); err != nil {
				t.Fatal(err)
			}
			if err := c.write(s); err != nil {
				t.Fatal(err)
			}
			if kids, err := s.Children("d"); err != nil || !c.want(kids) {
				t.Errorf("the listing of d after %s: %+v, %v", c.name, kids, err)
			}
		})
	}
}

func shows(name string) func([]stored.Entry) bool {
	return func(es []stored.Entry) bool { return len(es) == 1 && es[0].Display == name }
}

func nameIs(name string) func([]stored.Entry) bool {
	return func(es []stored.Entry) bool { return len(es) == 1 && es[0].Name == name }
}

func sized(n int64) func([]stored.Entry) bool {
	return func(es []stored.Entry) bool { return len(es) == 1 && es[0].Size == n }
}

func timed(at time.Time) func([]stored.Entry) bool {
	return func(es []stored.Entry) bool { return len(es) == 1 && es[0].Mtime.Equal(at) }
}

func empty(es []stored.Entry) bool { return len(es) == 0 }
