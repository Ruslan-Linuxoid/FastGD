package drivechanges_test

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func TestInitialLoadShowsOnlyMyDrive(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		root := s.emu.Root()
		docs := s.emu.Mkdir(root, "Docs")
		s.emu.WriteFile(docs, "a.txt", []byte("a"))
		old := s.emu.Put(driveemulator.File{Name: "Old", MimeType: driveemulator.MimeFolder, Parents: []string{root},
			Trashed: true})
		s.emu.WriteFile(old, "inner.txt", []byte("i"))
		s.emu.Put(driveemulator.File{Name: "gone.txt", MimeType: "text/plain", Parents: []string{root}, Trashed: true})

		s.emu.Put(driveemulator.File{Name: "shared.pdf", MimeType: "application/pdf"})
		s.emu.Put(driveemulator.File{Name: "deep.pdf", MimeType: "application/pdf",
			Parents: []string{"1foreignFolderNotInMyDrive"}})
		s.start()
		if got, want := s.names(""), []string{"Docs"}; !slices.Equal(got, want) {
			t.Fatalf("root lists %q, want %q", got, want)
		}
		if got := s.names("Docs"); !slices.Equal(got, []string{"a.txt"}) {
			t.Fatalf("Docs lists %q", got)
		}
		for _, p := range []string{"Old", "Old/inner.txt", "gone.txt", "shared.pdf", "deep.pdf"} {
			if _, err := s.at(p); !errors.Is(err, errNoName) {
				t.Errorf("the mount shows %s: %v", p, err)
			}
		}
	})
}

func TestSimilarFolderNamesStayApart(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		names := []string{"a_b", "aXb", "Photos", "photos", "a%b"}
		for _, name := range names {
			s.emu.WriteFile(s.emu.Mkdir(s.emu.Root(), name), "in "+name, nil)
		}
		s.start()
		got := s.names("")
		slices.Sort(got)
		if want := []string{"Photos", "a%b", "aXb", "a_b", "photos"}; !slices.Equal(got, want) {
			t.Fatalf("root lists %q, want %q", got, want)
		}
		for _, name := range names {
			if got := s.names(name); !slices.Equal(got, []string{"in " + name}) {
				t.Errorf("%s lists %q", name, got)
			}
		}
		if _, err := s.at("PHOTOS"); !errors.Is(err, errNoName) {
			t.Fatalf("the mount shows PHOTOS: %v", err)
		}
	})
}

func TestLoadCutShortIsDoneAnew(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {

		const files = 15
		for i := range files {
			s.emu.WriteFile(s.emu.Root(), fmt.Sprintf("f%04d", i), nil)
		}
		s.emu.API.OnListPage(func(n int) {
			if n == 1 {
				s.emu.SetOffline(true)
			}
		})
		s.open()
		if err := s.InitialLoad(context.Background()); err == nil {
			t.Fatal("a load of the tree that was cut short went through")
		}
		s.emu.API.OnListPage(nil)
		s.emu.SetOffline(false)
		s.restart()
		if err := s.InitialLoad(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got := len(s.names("")); got != files {
			t.Fatalf("after the load was done anew the root lists %d files, want %d", got, files)
		}
	}, driveemulator.WithPageMax(10))
}

func TestInitialLoadReadsAllPages(t *testing.T) {

	onStand(t, func(t *testing.T, s *stand) {
		dir := s.emu.Mkdir(s.emu.Root(), "big")
		for i := range 25 {
			s.emu.WriteFile(dir, fmt.Sprintf("f%04d", i), nil)
		}
		s.emu.ResetRequests()
		s.start()
		if got := len(s.names("big")); got != 25 {
			t.Fatalf("big lists %d files, want 25", got)
		}

		pages := map[string]bool{}
		for _, r := range s.emu.Requests() {
			if r.Path == "/drive/v3/files" {
				pages[r.Query.Get("pageToken")] = true
				if r.Query.Get("pageSize") != "1000" {
					t.Errorf("list page size %q, want 1000", r.Query.Get("pageSize"))
				}
			}
		}
		if len(pages) != 3 {
			t.Fatalf("%d list pages, want 3", len(pages))
		}
	}, driveemulator.WithPageMax(10))
}

func TestDuplicateAndSlashNames(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		root := s.emu.Root()
		at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		older := s.emu.Put(driveemulator.File{Name: "IMG.jpg", MimeType: "image/jpeg", Parents: []string{root},
			Content: []byte("1"), Created: at.Add(-2 * time.Hour)})
		s.emu.Put(driveemulator.File{Name: "IMG.jpg", MimeType: "image/jpeg", Parents: []string{root},
			Content: []byte("22"), Created: at.Add(-time.Hour)})
		s.emu.WriteFile(root, "a/b.txt", []byte("333"))
		s.start()
		const dup = "IMG (1).jpg"
		got := s.names("")
		slices.Sort(got)
		if want := []string{dup, "IMG.jpg", "a／b.txt"}; !slices.Equal(got, want) {
			t.Fatalf("root lists %q, want %q", got, want)
		}
		for name, size := range map[string]int64{"IMG.jpg": 1, dup: 2, "a／b.txt": 3} {
			if it := s.mustAt(name); it.Size != size {
				t.Fatalf("%s holds %d bytes, want %d: %+v", name, it.Size, size, it)
			}
		}
		if _, err := s.at("IMG [" + older[:8] + "].jpg"); !errors.Is(err, errNoName) {
			t.Fatalf("the mount shows the older file by its fileId: %v", err)
		}
	})
}

func TestLoadedItemsAreFoundByIDAndPath(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		a := s.emu.Mkdir(s.emu.Root(), "a")
		c := s.emu.WriteFile(s.emu.Mkdir(a, "b"), "c.txt", []byte("hello"))

		shared := s.emu.Put(driveemulator.File{Name: "Team", MimeType: driveemulator.MimeFolder})
		inShared := s.emu.WriteFile(shared, "plan.txt", []byte("p"))
		s.start()
		it, err := s.store.ByID(c)
		if err != nil {
			t.Fatal(err)
		}
		sum := md5.Sum([]byte("hello"))
		if it.MD5 != hex.EncodeToString(sum[:]) || it.Version != 1 || it.Size != 5 {
			t.Fatalf("c.txt in the database: %+v", it)
		}
		if p, err := s.store.Path(c); err != nil || p != "My Drive/a/b/c.txt" {
			t.Fatalf("Path(c.txt) = %q, %v", p, err)
		}
		for _, id := range []string{shared, inShared} {
			if p, err := s.store.Path(id); !errors.Is(err, database.ErrNotShown) {
				t.Errorf("Path(%s) = %q, %v; want ErrNotShown", id, p, err)
			}
		}
		if got := s.names(""); !slices.Equal(got, []string{"a"}) {
			t.Fatalf("root lists %q", got)
		}
	})
}

func TestSeveralParentsUseTheFirst(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		first := s.emu.Mkdir(s.emu.Root(), "first")
		second := s.emu.Mkdir(s.emu.Root(), "second")
		s.emu.Put(driveemulator.File{Name: "f", MimeType: "text/plain", Parents: []string{first, second}})
		s.start()
		if got := s.names("first"); !slices.Equal(got, []string{"f"}) {
			t.Fatalf("first lists %q", got)
		}
		if got := s.names("second"); len(got) != 0 {
			t.Fatalf("second lists %q", got)
		}
	})
}
