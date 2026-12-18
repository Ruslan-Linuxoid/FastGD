package conflicts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type logged struct {
	mu    sync.Mutex
	lines []string
}

func (l *logged) Enabled(context.Context, slog.Level) bool { return true }

func (l *logged) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder
	b.WriteString(r.Message)
	r.Attrs(func(a slog.Attr) bool {
		fmt.Fprintf(&b, " %s=%v", a.Key, a.Value)
		return true
	})
	l.mu.Lock()
	l.lines = append(l.lines, b.String())
	l.mu.Unlock()
	return nil
}

func (l *logged) WithAttrs([]slog.Attr) slog.Handler { return l }

func (l *logged) WithGroup(string) slog.Handler { return l }

func (l *logged) tells(text string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, line := range l.lines {
		if strings.Contains(line, text) {
			return true
		}
	}
	return false
}

func (d *drive) trash(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	f := d.files[id]
	f.Trashed, f.OwnTrashed, f.Version = true, true, f.Version+1
	d.files[id] = f
}

func (d *drive) remove(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.files, id)
	delete(d.content, id)
}

func (s settling) polled(t *testing.T, ids ...string) {
	t.Helper()
	var (
		applied []stored.Applied
		renamed []stored.Item
		paths   map[stored.Ino]string
	)
	batch := make([]stored.Change, 0, len(ids))
	for _, id := range ids {
		ch, old := s.change(t, id)
		if paths == nil {
			paths = s.goingPaths(t, ch, old)
		}
		if !ch.Removed && RenamedBoth(old, ch.Item) {
			renamed = append(renamed, ch.Item)
		}
		batch = append(batch, ch)
	}
	err := s.shown.Made(func(v database.Visible) (err error) {
		applied, err = v.ApplyChanges(batch, "token", keepLocal{})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	s.ResolveChanged(context.Background(), applied, renamed, paths)
}

func (s settling) goingPaths(t *testing.T, ch stored.Change, old stored.Item) map[stored.Ino]string {
	t.Helper()
	if old.Kind != drivekinds.KindDir || !ch.Removed && !ch.Item.Trashed {
		return nil
	}
	paths, err := filetree.New(s.store).UnuploadedPaths()
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func (s settling) change(t *testing.T, id string) (ch stored.Change, old stored.Item) {
	t.Helper()
	old, err := s.store.ByID(id)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := s.d.Get(context.Background(), id)
	if f == nil {
		if err := s.edits.Changes.RemoveClean(old); err != nil {
			t.Fatal(err)
		}
		return stored.Change{ID: id, Removed: true}, old
	}
	it := filetree.ItemOf(*f, slog.New(slog.DiscardHandler))
	if kernelview.ContentChanged(old, it) {
		_, err := s.edits.Changes.DropClean(old, func(now stored.Item) bool { return kernelview.ContentChanged(now, it) })
		if err != nil {
			t.Fatal(err)
		}
	}
	return stored.Change{ID: id, Item: it}, old
}

func (s settling) read(t *testing.T, path string) []byte {
	t.Helper()
	it := s.at(t, path)
	f := s.edits.FileOf(it)
	r, err := s.cache.Open(f)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	b := make([]byte, f.Size)
	if n, err := r.ReadAt(context.Background(), f, b, 0); err != nil || int64(n) != f.Size {
		t.Fatalf("read %d of %d bytes of %s: %v", n, f.Size, path, err)
	}
	return b
}

var errNoName = errors.New("no such name")

const lostDir = "/" + drivekinds.LostName + "/" + drivekinds.MyDriveName

func (s settling) lookup(path string) (stored.Item, error) {
	from := "root"
	if rest, ok := strings.CutPrefix(path, "/"); ok {
		from, path = drivekinds.TopID, rest
	}
	it, err := s.store.ByID(from)
	if err != nil || path == "" {
		return it, err
	}
	for name := range strings.SplitSeq(path, "/") {
		entries, err := s.store.Children(it.ID)
		if err != nil {
			return it, err
		}
		found := false
		for _, e := range entries {
			if e.Display == name {
				it, found = e.Item, true
				break
			}
		}
		if !found {
			return it, fmt.Errorf("%s of %s: %w", name, path, errNoName)
		}
	}
	return it, nil
}

func (s settling) at(t *testing.T, path string) stored.Item {
	t.Helper()
	it, err := s.lookup(path)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func (s settling) names(t *testing.T, path string) []string {
	t.Helper()
	entries, err := s.store.Children(s.at(t, path).ID)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Display)
	}
	return names
}

func (s settling) dirHere(t *testing.T, parent, name string) stored.Item {
	t.Helper()
	if err := filetree.New(s.store).AddIDs([]string{"id-" + name}); err != nil {
		t.Fatal(err)
	}
	it, err := filetree.Create(s.store.Visible(), stored.Item{Kind: drivekinds.KindDir, Name: name, Parent: parent,
		Mtime: time.Now(), Ctime: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	return it
}
