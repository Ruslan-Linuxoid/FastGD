package kernelview

import (
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type listener struct {
	mu    sync.Mutex
	notes []Note

	held chan struct{}
}

func (l *listener) listen(v *View) {
	v.Listen()
	go func() {
		for {
			t, ok := v.Next()
			if !ok {
				return
			}
			go func() {
				l.mu.Lock()
				l.notes = append(l.notes, t.Notes...)
				held := l.held
				l.mu.Unlock()
				if held != nil {
					<-held
				}
				t.Done()
			}()
		}
	}()
}

func (l *listener) taken() []Note {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.notes)
}

func viewOver(t *testing.T) (v *View, dir, file stored.Item) {
	t.Helper()
	store, err := database.Open(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	items := []stored.Item{{ID: "dir", Parent: "root", Name: "dir", Kind: drivekinds.KindDir},
		{ID: "file", Parent: "dir", Name: "a.txt", Kind: drivekinds.KindFile, Version: 1, MD5: "one", Size: 3}}
	if err := store.PutItems(items); err != nil {
		t.Fatal(err)
	}
	if dir, err = store.ByID("dir"); err != nil {
		t.Fatal(err)
	}
	if file, err = store.ByID("file"); err != nil {
		t.Fatal(err)
	}
	v = New(filetree.New(store), slog.New(slog.DiscardHandler))
	t.Cleanup(v.Stop)
	return v, dir, file
}

func TestTheNotesGoToWhoListens(t *testing.T) {
	t.Parallel()
	v, dir, file := viewOver(t)
	v.Named(dir.Ino, "early.txt")
	v.Wait()
	l := &listener{}
	l.listen(v)
	v.Named(dir.Ino, "a.txt")
	v.Rewritten(file.Ino)
	v.Restated(file.Ino)
	v.Wait()
	got := l.taken()
	slices.SortFunc(got, func(a, b Note) int { return int(a.Kind) - int(b.Kind) })
	want := []Note{{Kind: Entry, Ino: uint64(dir.Ino), Name: "a.txt"}, {Kind: Attrs, Ino: uint64(file.Ino)},
		{Kind: Content, Ino: uint64(file.Ino)}}
	if !slices.Equal(got, want) {
		t.Errorf("the listener took %+v, want %+v", got, want)
	}
}

func TestAChangeFromDriveWaitsForTheKernel(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		v, dir, file := viewOver(t)
		l := &listener{held: make(chan struct{})}
		l.listen(v)
		newer := file
		newer.Version, newer.MD5 = 2, "two"
		renamed := file
		renamed.Version, renamed.Name = 3, "b.txt"
		returned := make(chan struct{})
		go func() {
			defer close(returned)
			_, err := v.Remote([]stored.Item{file}, []string{file.ID}, false,
				func(database.Visible) ([]stored.Applied, error) {
					return []stored.Applied{{Before: &file, After: &newer}, {Before: &file, After: &renamed}}, nil
				})
			if err != nil {
				t.Error(err)
			}
		}()
		for len(l.taken()) == 0 {
			time.Sleep(time.Millisecond)
		}
		select {
		case <-returned:
			t.Fatal("the change returned before the kernel was told of it")
		case <-time.After(50 * time.Millisecond):
		}
		close(l.held)
		<-returned
		got := l.taken()
		for _, want := range []Note{{Kind: Content, Ino: uint64(file.Ino)}, {Kind: Attrs, Ino: uint64(file.Ino)},
			{Kind: Entry, Ino: uint64(dir.Ino), Name: "a.txt"}} {
			if !slices.Contains(got, want) {
				t.Errorf("the listener took %+v, without %+v", got, want)
			}
		}
	})
}

func TestAChangeThatKeepsTheNameLeavesItInTheKernel(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		v, _, file := viewOver(t)
		l := &listener{}
		l.listen(v)
		newer := file
		newer.Version = 2
		_, err := v.Remote([]stored.Item{file}, []string{file.ID}, false,
			func(database.Visible) ([]stored.Applied, error) {
				return []stored.Applied{{Before: &file, After: &newer}}, nil
			})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := l.taken(), []Note{{Kind: Attrs, Ino: uint64(file.Ino)}}; !slices.Equal(got, want) {
			t.Fatalf("the listener took %+v, not %+v", got, want)
		}
	})
}

func TestAStoppedViewHoldsNothingUp(t *testing.T) {
	t.Parallel()
	v, dir, _ := viewOver(t)
	v.Listen()
	v.Stop()
	if _, ok := v.Next(); ok {
		t.Error("a stopped view hands a batch of notes")
	}
	v.Named(dir.Ino, "a.txt")
	v.Wait()
}

func TestASecondNameIsOfSharedWithMe(t *testing.T) {
	t.Parallel()
	shared := stored.Item{ID: drivekinds.SharedWithMeID}
	if !SecondName(shared, stored.Item{Parent: "folder"}) {
		t.Error("an item of a folder shown in Shared with me has no second name there")
	}
	if SecondName(shared, stored.Item{Parent: drivekinds.SharedWithMeID}) || SecondName(stored.Item{ID: "folder"},
		stored.Item{Parent: "folder"}) {
		t.Error("an item in its own folder shows under a second name")
	}
}
