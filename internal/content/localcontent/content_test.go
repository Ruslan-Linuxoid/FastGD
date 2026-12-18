package localcontent_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type cache struct {
	dir      string
	marked   map[string]bool
	cleared  []string
	replaced []string
	barred   []string
}

func newCache(t *testing.T) *cache {
	t.Helper()
	return &cache{dir: t.TempDir(), marked: map[string]bool{}}
}

func (c *cache) Path(id string) string { return filepath.Join(c.dir, id) }

func (c *cache) Create(id string) (*os.File, error) {
	return os.OpenFile(c.Path(id), os.O_RDWR|os.O_CREATE, 0o600)
}

func (c *cache) Clear(id string, _ diskio.Who) error { c.cleared = append(c.cleared, id); return nil }

func (c *cache) Mark(id string) bool {
	was := c.marked[id]
	c.marked[id] = true
	return was
}

func (c *cache) Unmark(id string) { delete(c.marked, id) }

func (c *cache) Bar(id string) { c.barred = append(c.barred, id) }

func (c *cache) Hold(bool, ...stored.Ino) *actionqueue.Ticket { return nil }

func (c *cache) Load(stored.Ino) error { return nil }

func (c *cache) Replace(_ stored.Ino, as string) error {
	c.replaced = append(c.replaced, as)
	return nil
}

func content(t *testing.T, c *cache, id, want string) {
	t.Helper()
	if got, err := os.ReadFile(c.Path(id)); err != nil || string(got) != want {
		t.Fatalf("%s holds %q, %v; want %q", id, got, err, want)
	}
}

func TestAFileMadeHereHoldsItsContent(t *testing.T) {
	t.Parallel()
	c := newCache(t)
	l := localcontent.New(c)
	if err := l.PutLocal("1abc", []byte("made here")); err != nil {
		t.Fatal(err)
	}
	content(t, c, "1abc", "made here")
	if n, _, err := l.LocalStat("1abc"); err != nil || n != int64(len("made here")) {
		t.Fatalf("the size is %d, %v", n, err)
	}
}

func TestASecondNameIsTheSameFileAndIsMarked(t *testing.T) {
	t.Parallel()
	c := newCache(t)
	l := localcontent.New(c)
	if err := l.PutLocal("1abc", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := l.LinkLocal(1, "1abc", "2def"); err != nil {
		t.Fatal(err)
	}
	a, _ := os.Stat(c.Path("1abc"))
	b, err := os.Stat(c.Path("2def"))
	if err != nil || !os.SameFile(a, b) || !c.marked["2def"] || !slices.Contains(c.cleared, "2def") {
		t.Fatalf("the second name: %v, marked %v, cleared %q", err, c.marked["2def"], c.cleared)
	}
	if err := l.UnlinkLocal(1, "2def"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.Path("2def")); !errors.Is(err, os.ErrNotExist) || c.marked["2def"] {
		t.Fatalf("the dropped name: %v, marked %v", err, c.marked["2def"])
	}
	content(t, c, "1abc", "x")
}

func TestUnlinkSharedDropsOnlyASecondNameOfTheSameFile(t *testing.T) {
	t.Parallel()
	c := newCache(t)
	l := localcontent.New(c)
	if err := l.PutLocal("1abc", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := l.PutLocal("3ghi", []byte("other")); err != nil {
		t.Fatal(err)
	}
	if err := l.LinkLocal(1, "1abc", "2def"); err != nil {
		t.Fatal(err)
	}
	if err := l.UnlinkShared("3ghi", "2def"); err != nil {
		t.Fatal(err)
	}
	content(t, c, "3ghi", "other")
	if err := l.UnlinkShared("1abc", "2def"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.Path("1abc")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the first name of the shared file stays: %v", err)
	}
	content(t, c, "2def", "x")
	if err := l.UnlinkShared("gone", "2def"); err != nil {
		t.Fatalf("a name that is not there: %v", err)
	}
}

func TestASwapMovesTheContentOnlyOnceCommitted(t *testing.T) {
	t.Parallel()
	c := newCache(t)
	l := localcontent.New(c)
	if err := l.PutLocal("1abc", []byte("mine")); err != nil {
		t.Fatal(err)
	}
	if err := l.PutLocal("2def", []byte("theirs")); err != nil {
		t.Fatal(err)
	}
	requireFailedSwapLeavesBoth(t, c, l)
	if err := l.SwapLocal(1, "1abc", 2, "2def", func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	content(t, c, "2def", "mine")
	if _, err := os.Stat(c.Path("1abc")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the old name stays after the swap: %v", err)
	}
	if !c.marked["2def"] || c.marked["1abc"] || !slices.Equal(c.replaced, []string{"2def"}) {
		t.Fatalf("after the swap marked %v, replaced %q", c.marked, c.replaced)
	}
}

func requireFailedSwapLeavesBoth(t *testing.T, c *cache, l *localcontent.Content) {
	t.Helper()
	refused := errors.New("refused")
	if err := l.SwapLocal(1, "1abc", 2, "2def", func() error { return refused }); !errors.Is(err, refused) {
		t.Fatalf("a swap whose commit fails: %v", err)
	}
	content(t, c, "1abc", "mine")
	content(t, c, "2def", "theirs")
	if c.marked["1abc"] || len(c.replaced) != 0 {
		t.Fatalf("a failed swap left the mark %v and the replacement %q", c.marked["1abc"], c.replaced)
	}
}

func TestAMoveOfNoFileDoesNothing(t *testing.T) {
	t.Parallel()
	c := newCache(t)
	l := localcontent.New(c)
	if err := l.PutLocal("2def", []byte("kept")); err != nil {
		t.Fatal(err)
	}
	if err := l.MoveLocal("1abc", "2def", diskio.Program); err != nil {
		t.Fatal(err)
	}
	content(t, c, "2def", "kept")
}
