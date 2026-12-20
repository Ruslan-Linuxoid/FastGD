package localedits

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func (d *inDrive) Get(_ context.Context, id string) (*driveapi.File, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asked++
	if d.down {
		return nil, io.ErrUnexpectedEOF
	}
	return &driveapi.File{ID: id, Size: int64(len(d.content)), MD5: sumOf(d.content), HeadRevision: "r1"}, nil
}

func (d *inDrive) KeepRevision(context.Context, string, string, bool) error { return nil }

func (d *inDrive) StreamRevision(ctx context.Context, id, _ string, off, length int64, sink func([]byte) error) error {
	return d.stream(ctx, id, "", off, length, sink)
}

func (d *inDrive) stream(_ context.Context, _, _ string, off, length int64, sink func([]byte) error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.downloads++
	if d.down {
		return io.ErrUnexpectedEOF
	}
	return sink(d.content[off : off+length])
}

func (d *inDrive) set(down bool) {
	d.mu.Lock()
	d.down = down
	d.mu.Unlock()
}

func (d *inDrive) counts() (downloads, asked int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.downloads, d.asked
}

func sumOf(b []byte) string {
	sum := md5.Sum(b)
	return hex.EncodeToString(sum[:])
}

type noDrive struct{ t *testing.T }

func (d noDrive) Get(context.Context, string) (*driveapi.File, error) {
	d.t.Error("Drive was asked for an item")
	return nil, driveerrors.ErrNotFound
}

func (d noDrive) KeepRevision(context.Context, string, string, bool) error {
	d.t.Error("Drive was asked to mark a revision")
	return driveerrors.ErrNoRevision
}

func (d noDrive) StreamRevision(context.Context, string, string, int64, int64, func([]byte) error) error {
	d.t.Error("Drive was asked for a revision")
	return driveerrors.ErrNoRevision
}

type kept struct {
	*Files

	store *database.Store
	clean *contentcache.Cache
	local *localcontent.Content
	q     *actionqueue.Queue
}

func open(t *testing.T) kept {
	t.Helper()
	return openOver(t, t.TempDir(), noDrive{t}, nil, nil)
}

func openOver(t *testing.T, dir string, d drive, source contentcache.Source, fault func(string) error) kept {
	t.Helper()
	store, err := database.Open(filepath.Join(dir, "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if err := store.SetState(statekeys.RootID, "root"); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	q := actionqueue.New()
	clean, err := contentcache.New(contentcache.Options{Dir: filepath.Join(dir, "content"), Records: store.Content(),
		Size: 1 << 30,
		Log:  log, Queue: q,
		Clock: clock.NewFake(time.Now()), Source: downloadFunc(source)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(clean.Close)
	local := localcontent.New(clean.Slots())
	m := Open(Options{
		Disk: clean, Local: local, Store: store.Local(), Marks: store.Local(), Drive: d,
		Source: sources{source, d.StreamRevision}, Clock: clock.NewFake(time.Now()), Log: log, Queue: q,
		RetryAfter: time.Hour,
	}, fault)
	return kept{m, store, clean, local, q}
}

func (k kept) fromDrive(t *testing.T, d *inDrive) stored.Item {
	t.Helper()
	sum := sumOf(d.content)
	err := k.store.PutItems([]stored.Item{{ID: d.id, Kind: drivekinds.KindFile, Name: "f.bin", Parent: "root",
		Size: int64(len(d.content)), MD5: sum, Rev: "r1", Version: 1}})
	if err != nil {
		t.Fatal(err)
	}
	it, err := k.store.ByID(d.id)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func (k kept) whole(t *testing.T, ino stored.Ino) []byte {
	t.Helper()
	it := k.item(t, ino)
	size, _, _ := k.Keeper.Seen(ino)
	got := make([]byte, size)
	if n, err := k.Read(t.Context(), it, got, 0); err != nil || int64(n) != size {
		t.Fatalf("read %d of %d bytes: %v", n, size, err)
	}
	return got
}

func (k kept) created(t *testing.T, id, name string, content []byte) stored.Item {
	t.Helper()
	if err := (filetree.New(k.store)).AddIDs([]string{id}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	it, err := filetree.Create(k.store.Visible(), stored.Item{Kind: drivekinds.KindFile, Name: name, Parent: "root",
		Mtime: now, Ctime: now})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.local.CreateLocal(it.ID); err != nil {
		t.Fatal(err)
	}
	if err := k.Changes.Write(context.Background(), it, 0, content); err != nil {
		t.Fatal(err)
	}
	return k.item(t, it.Ino)
}

func (k kept) item(t *testing.T, ino stored.Ino) stored.Item {
	t.Helper()
	it, err := k.store.ByIno(ino)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func (k kept) uploaded(t *testing.T, it stored.Item) outcome {
	t.Helper()
	st, gen, size, mtime := k.Keeper.Snap(it)

	content, err := os.ReadFile(k.clean.Path(it.ID))
	if err != nil {
		t.Fatal(err)
	}
	sum := fmt.Sprintf("%x", md5.Sum(content[:size]))
	out, err := k.Recorder.record(st, editstate.Upload{
		Item: it, Gen: gen, Size: size, Remote: stored.Remote{MD5: sum, Version: 2, Rev: "r1"}, SentMD5: sum,
		SentMeta: stored.Sent{Name: it.Name, Parent: it.Parent, Mtime: mtime},
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (m *Files) Read(ctx context.Context, it stored.Item, dest []byte, off int64) (n int, err error) {
	err = m.Bases.WithBase(ctx, it.Ino, func() (err error) {
		n, err = m.Bases.ReadLocal(ctx, m.Bases.Local(it), dest, off)
		return err
	})
	return n, err
}

func (m *Files) Persist(it stored.Item) error {
	st := m.Keeper.Lock(it)
	defer st.Unlock()
	after := it.UploadAfter
	if st.Writers == 0 {
		after = m.uploadDue(it.Ino)
	}
	return m.Changes.persist(it.Ino, st, after)
}

func (m *Files) FillBases(ctx context.Context) {
	var wg sync.WaitGroup
	for _, ino := range m.Bases.DueBases() {
		wg.Go(func() { _, _ = m.Bases.FetchWanted(ctx, ino) })
	}
	wg.Wait()
}

func page() int64 { return sparse.HoleUnit() }

func (k kept) opened(t *testing.T, name string) stored.Item {
	t.Helper()
	if err := filetree.New(k.store).AddIDs([]string{"id-" + name}); err != nil {
		t.Fatal(err)
	}
	if err := k.store.PutItems([]stored.Item{{ID: "root", Kind: drivekinds.KindDir, Name: "My Drive"}}); err != nil {
		t.Fatal(err)
	}
	root, err := k.store.ByID("root")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	it, err := k.Changes.Create(k.store.Visible(), stored.Item{Kind: drivekinds.KindFile, Name: name,
		Mtime: now, Ctime: now}, root.Ino, emptyIdle)
	if err != nil {
		t.Fatal(err)
	}
	if err := k.local.CreateLocal(it.ID); err != nil {
		t.Fatal(err)
	}
	k.Changes.AddWriter(it)
	return k.item(t, it.Ino)
}

func (k kept) write(t *testing.T, ino stored.Ino, off int64, data string) {
	t.Helper()
	if err := k.Changes.Write(context.Background(), k.item(t, ino), off, []byte(data)); err != nil {
		t.Fatalf("write at %d: %v", off, err)
	}
}

const emptyIdle = 10 * time.Minute

type downloadFunc contentcache.Source

func (d downloadFunc) Download(ctx context.Context, id, rev string, off, length int64, sink func([]byte) error) error {
	return d(ctx, id, rev, off, length, sink)
}
