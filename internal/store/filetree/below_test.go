package filetree

import (
	"slices"
	"strconv"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func exec(t *testing.T, tree Tree, stmts ...string) {
	t.Helper()
	if err := tree.s.InTx("set up", func(tx database.Tx) error {
		for _, q := range stmts {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestUnsentBelowCountsOnlyWhatWaitsForDrive(t *testing.T) {
	t.Parallel()
	for what, c := range map[string]struct {
		set  string
		want bool
	}{
		"nothing changed":            {``, false},
		"the folder itself changed":  {`UPDATE items SET dirty = 1 WHERE id = 'top'`, false},
		"content changed deep below": {`UPDATE items SET dirty = 1 WHERE id = 'f'`, true},
		"a rename deep below":        {`UPDATE items SET name = 'g.txt', meta_dirty = 1 WHERE id = 'f'`, true},
		"a file made here":           {`UPDATE items SET r_exists = 0 WHERE id = 'f'`, true},
		"a service item":             {`UPDATE items SET dirty = 1, service = 1 WHERE id = 'f'`, false},
		"an item of Lost and Found":  {`UPDATE items SET dirty = 1, lost = 1 WHERE id = 'f'`, false},
		"made and trashed untried":   {`UPDATE items SET r_exists = 0, trashed = 1 WHERE id = 'f'`, false},
		"made, tried, then trashed": {
			`UPDATE items SET r_exists = 0, trashed = 1, create_tried = 1 WHERE id = 'f'`, true},
		"a change in another folder": {`UPDATE items SET dirty = 1 WHERE id = 'other'`, false},
	} {
		tree := openTest(t)
		setRoot(t, tree)
		mustPut(t, tree, dir("top", "root", "Top"), dir("mid", "top", "Mid"), file("f", "mid", "f.txt"),
			file("other", "root", "o.txt"))
		if c.set != "" {
			exec(t, tree, c.set)
		}
		got, err := tree.UnsentBelow("top")
		if err != nil || got != c.want {
			t.Errorf("%s: unsent below %v, %v; want %v", what, got, err, c.want)
		}
	}
}

func TestChainWalksUpToTheRoot(t *testing.T) {
	t.Parallel()
	tree := openTest(t)
	setRoot(t, tree)
	mustPut(t, tree, dir("a", "root", "A"), dir("b", "a", "B"), dir("x", "y", "X"), dir("y", "x", "Y"))
	if got, err := Chain(tree.s, "b"); err != nil || !slices.Equal(got, []string{"b", "a", "root", drivekinds.TopID}) {
		t.Errorf("the chain of b is %q, %v", got, err)
	}
	if got, err := Chain(tree.s, "gone"); err != nil || !slices.Equal(got, []string{"gone"}) {
		t.Errorf("the chain of a folder not there is %q, %v", got, err)
	}
	if got, err := Chain(tree.s, "x"); err != nil || !slices.Equal(got, []string{"x", "y"}) {
		t.Errorf("the chain of folders inside one another is %q, %v", got, err)
	}
	if err := tree.s.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := Chain(tree.s, "b"); err == nil {
		t.Errorf("the chain over a database that cannot be read is %q", got)
	}
}

func TestChainStopsAtTheBoundOfWalks(t *testing.T) {
	t.Parallel()
	tree := openTest(t)
	setRoot(t, tree)
	parent := "root"
	for i := range drivekinds.WalkDepth + 10 {
		id := "d" + strconv.Itoa(i)
		mustPut(t, tree, dir(id, parent, id))
		parent = id
	}
	if got, err := Chain(tree.s, parent); err != nil || len(got) != drivekinds.WalkDepth+1 || got[0] != parent {
		t.Errorf("the chain of a folder deeper than the bound has %d ids, %v", len(got), err)
	}
}
