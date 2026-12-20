package conflicts

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"log/slog"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type drive struct {
	mu      sync.Mutex
	files   map[string]driveapi.File
	content map[string][]byte
}

func newDrive() *drive {
	return &drive{files: map[string]driveapi.File{}, content: map[string][]byte{}}
}

func (d *drive) Get(_ context.Context, id string) (*driveapi.File, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	f, ok := d.files[id]
	if !ok {
		return nil, driveerrors.ErrNotFound
	}
	return &f, nil
}

func (d *drive) KeepRevision(context.Context, string, string, bool) error { return nil }

func (d *drive) StreamRevision(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error {
	return d.stream(ctx, id, rev, off, length, sink)
}

func (d *drive) stream(_ context.Context, id, _ string, off, length int64, sink func([]byte) error) error {
	d.mu.Lock()
	c := d.content[id]
	d.mu.Unlock()
	return sink(c[off : off+length])
}

func (d *drive) put(id, name, parent string, content []byte) driveapi.File {
	d.mu.Lock()
	defer d.mu.Unlock()
	mime := "application/octet-stream"
	if content == nil {
		mime = driveapi.MimeFolder
	}
	f := driveapi.File{ID: id, Name: name, MimeType: mime, Parents: []string{parent}, Size: int64(len(content)),
		MD5: md5Hex(content), HeadRevision: "r" + md5Hex(content)[:6], Modified: time.Unix(1000, 0),
		Version: d.files[id].Version + 1,
		Can: driveapi.Rights{ModifyContent: true, Trash: true, Rename: true, Move: true, AddChildren: true,
			RemoveChildren: true, Download: true}}
	d.files[id], d.content[id] = f, content
	return f
}

func md5Hex(b []byte) string {
	sum := md5.Sum(b)
	return hex.EncodeToString(sum[:])
}

func randomBytes(n int, seed uint64) []byte {
	rng := rand.New(rand.NewPCG(seed, seed))
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(rng.Uint32())
	}
	return b
}

type noneOpen struct{}

func (noneOpen) Opened(stored.Ino) bool { return false }

type settling struct {
	*Resolver

	store *database.Store
	cache *contentcache.Cache
	edits *localedits.Files
	shown *kernelview.View
	view  *viewRecords
	d     *drive
	logs  *logged
	seals *encryption.Seals
	q     *actionqueue.Queue
}

func settle(t *testing.T, dir string, d *drive, fault func(step string) error) settling {
	t.Helper()
	store := rootedIn(t, dir)
	logs := &logged{}
	log := slog.New(logs)
	q := actionqueue.New()
	cache, err := contentcache.New(contentcache.Options{Dir: filepath.Join(dir, "content"), Records: store.Content(),
		Size: 1 << 30, Log: log, Queue: q, Clock: clock.NewFake(time.Now()), Source: downloadFunc(d.stream)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cache.Close)
	local := localcontent.New(cache.Slots())
	edits := localedits.Open(localedits.Options{Disk: cache, Local: local, Store: store.Local(),
		Marks: store.Local(), Drive: d,
		Source: sources{d.stream, d.StreamRevision}, Clock: clock.NewFake(time.Now()), Log: log, Queue: q,
		RetryAfter: time.Hour}, nil)
	view := &viewRecords{Tree: filetree.New(store), t: t}
	shown := kernelview.New(view, log)
	t.Cleanup(func() { view.stop(shown) })
	seals, err := encryption.NewPolicy(store, encryption.Access{}, q, dir, "", log)
	if err != nil {
		t.Fatal(err)
	}
	r := New(Options{Store: store, Cache: cache, Local: local, Edits: edits, Shown: shown, Opened: noneOpen{}, Log: log,
		Clock: clock.NewFake(time.Now()), Drive: d, Seals: seals.Kept, Queue: q}, fault)
	return settling{Resolver: r, store: store, cache: cache, edits: edits, shown: shown, view: view, d: d, logs: logs,
		seals: seals.Kept, q: q}
}

func restarted(t *testing.T, s settling, dir string) settling {
	t.Helper()
	s.view.stop(s.shown)
	s.cache.Close()
	s.store.Close()
	s = settle(t, dir, s.d, nil)
	if err := s.Lost().Resume(); err != nil {
		t.Fatal(err)
	}
	if err := s.edits.Recover(); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s settling) fromDrive(t *testing.T, dirs []string, name string, content []byte) stored.Item {
	t.Helper()
	parent := "root"
	rows := make([]stored.Item, 0, len(dirs)+1)
	for _, dir := range dirs {
		id := "id-" + dir
		s.d.put(id, dir, parent, nil)
		rows = append(rows, stored.Item{ID: id, Kind: drivekinds.KindDir, Name: dir, Parent: parent, Version: 1})
		parent = id
	}
	f := s.d.put("id-"+name, name, parent, content)
	rows = append(rows, stored.Item{ID: f.ID, Kind: drivekinds.KindFile, Name: name, Parent: parent,
		Size: f.Size, MD5: f.MD5, Rev: f.HeadRevision, Version: 1})
	if err := s.store.PutItems(rows); err != nil {
		t.Fatal(err)
	}
	return itemOf(t, s.store, f.ID)
}

func (s settling) edited(t *testing.T, it stored.Item, off int64, patch []byte) []byte {
	t.Helper()
	s.write(t, it, off, patch)
	var fetches sync.WaitGroup
	for _, ino := range s.edits.Bases.DueBases() {
		fetches.Go(func() { _, _ = s.edits.Bases.FetchWanted(context.Background(), ino) })
	}
	fetches.Wait()
	local := append([]byte(nil), s.d.content[it.ID]...)
	copy(local[off:], patch)
	if !itemOf(t, s.store, it.ID).Dirty {
		t.Fatal("scenario not built: the edited file is clean")
	}
	return local
}

func (s settling) write(t *testing.T, it stored.Item, off int64, data []byte) {
	t.Helper()
	s.edits.Changes.AddWriter(it)
	if err := s.edits.Changes.Write(context.Background(), it, off, data); err != nil {
		t.Fatal(err)
	}
	s.edits.Changes.CloseWriter(it.Ino)
}

func (s settling) cached(t *testing.T, id string, size int64) []byte {
	t.Helper()
	b, err := os.ReadFile(s.cache.Path(id))
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(b)) < size {
		t.Fatalf("the cache keeps %d of the %d bytes of %s", len(b), size, id)
	}
	return b[:size]
}

func (s settling) lostFiles(t *testing.T) (files, notes []stored.Item) {
	t.Helper()
	inos := s.lostInos(t)
	for _, ino := range inos {
		it, err := s.store.ByIno(ino)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(it.Name, " (note).txt") {
			notes = append(notes, it)
		} else {
			files = append(files, it)
		}
	}
	return files, notes
}

func (s settling) lostInos(t *testing.T) []stored.Ino {
	t.Helper()
	rows, err := s.store.Read().Query(`SELECT ino FROM items WHERE lost = 1 AND kind = ?`, drivekinds.KindFile)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var inos []stored.Ino
	for rows.Next() {
		var ino stored.Ino
		if err := rows.Scan(&ino); err != nil {
			t.Fatal(err)
		}
		inos = append(inos, ino)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return inos
}

func (s settling) shelvedOne(t *testing.T, name string, want []byte) (stored.Item, string) {
	t.Helper()
	files, notes := s.lostFiles(t)
	if len(files) != 1 || len(notes) != 1 {
		t.Fatalf("Lost and Found holds %d files and %d notes, want one of each", len(files), len(notes))
	}
	lost, note := files[0], notes[0]
	ext := filepath.Ext(name)
	if !strings.HasPrefix(lost.Name, strings.TrimSuffix(name, ext)+" (conflict ") || !strings.HasSuffix(lost.Name, ext) {
		t.Fatalf("Lost and Found holds %q, want a conflict of %s", lost.Name, name)
	}
	if got := s.cached(t, lost.ID, lost.Size); string(got) != string(want) {
		t.Fatal("the file of Lost and Found does not hold the local version")
	}
	return lost, s.noteOf(t, lost, note)
}

type downloadFunc contentcache.Source

func (d downloadFunc) Download(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error {
	return d(ctx, id, rev, off, length, sink)
}
