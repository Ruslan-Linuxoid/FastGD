package upload_test

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivechanges"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/conflicts"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/upload"
)

var errNoName = errors.New("no such name here")

func (s *stand) at(path string) (stored.Item, error) {
	s.t.Helper()
	root, fromTop := drivekinds.TopID, strings.HasPrefix(path, "/")
	if !fromTop {
		var err error
		if root, _, err = s.store.GetState(statekeys.RootID); err != nil {
			s.t.Fatal(err)
		}
	}
	it, err := s.store.ByID(root)
	if err != nil {
		s.t.Fatal(err)
	}
	for part := range strings.SplitSeq(path, "/") {
		if part == "" {
			continue
		}
		entries, err := s.store.Children(it.ID)
		if err != nil {
			s.t.Fatal(err)
		}
		found := false
		for _, e := range entries {
			if e.Display == part {
				it, found = e.Item, true
				break
			}
		}
		if !found {
			return stored.Item{}, errNoName
		}
	}
	return it, nil
}

func (s *stand) item(path string) stored.Item {
	s.t.Helper()
	it, err := s.at(path)
	if err != nil {
		s.t.Fatalf("%s: %v", path, err)
	}
	return it
}

func (s *stand) made(dir, name string, kind drivekinds.Kind) stored.Item {
	s.t.Helper()
	p := s.item(dir)
	now := localedits.DriveTime(s.clock.Now())
	mime := driveapi.MimeFolder
	if kind == drivekinds.KindFile {
		mime = driveapi.MimeFor(name)
	}
	made := stored.Item{Kind: kind, Mime: mime, Name: name, Mtime: now, Ctime: now}
	var it stored.Item
	if err := s.shown.Made(func(v database.Visible) (err error) {
		it, err = s.edits.Changes.Create(v, made, p.Ino, upload.EmptyIdle)
		return err
	}); err != nil {
		s.t.Fatal(err)
	}
	if kind == drivekinds.KindFile {
		if err := s.edits.Create(it.ID); err != nil {
			s.t.Fatal(err)
		}
	}
	return it
}

func (s *stand) mkdir(dir, name string) {
	s.t.Helper()
	s.made(dir, name, drivekinds.KindDir)
}

func (s *stand) writeFile(dir, name string, content []byte) stored.Item {
	s.t.Helper()
	w := s.create(dir, name)
	w.write(0, content)
	w.close()
	return s.row(w.ino)
}

func (s *stand) create(dir, name string) writer {
	s.t.Helper()
	return s.writer(s.made(dir, name, drivekinds.KindFile))
}

func (s *stand) row(ino stored.Ino) stored.Item {
	s.t.Helper()
	it, err := s.store.ByIno(ino)
	if err != nil {
		s.t.Fatal(err)
	}
	return it
}

func (s *stand) remove(path string) {
	s.t.Helper()
	it := s.item(path)
	if err := s.shown.Local(func(v database.Visible) error { return filetree.Trash(v, it.Ino) }, it); err != nil {
		s.t.Fatal(err)
	}
	s.edits.Keeper.Recounted(it.Ino)
	s.settles.ForgetUnused(it.Ino)
}

func (s *stand) rewrite(path string, content []byte) {
	s.t.Helper()
	w := s.writer(s.item(path))
	w.truncate(0)
	w.write(0, content)
	w.close()
}

func (s *stand) mtime(ino stored.Ino) time.Time {
	if _, mtime, ok := s.edits.Keeper.Seen(ino); ok {
		return mtime
	}
	return s.row(ino).Mtime
}

func (s *stand) read(path string) []byte {
	s.t.Helper()
	f := s.edits.FileOf(s.item(path))
	r, err := s.cache.Open(f)
	if err != nil {
		s.t.Fatal(err)
	}
	defer r.Close()
	b := make([]byte, f.Size)
	if n, err := r.ReadAt(context.Background(), f, b, 0); err != nil || int64(n) != f.Size {
		s.t.Fatalf("read %d of %d bytes of %s: %v", n, f.Size, path, err)
	}
	return b
}

type tried struct {
	stored.Item

	Attempts  int
	NextTry   time.Time
	LastError string
}

func (s *stand) tried(ino stored.Ino) tried {
	s.t.Helper()
	ops, err := s.Rows().Ops(ino)
	if err != nil {
		s.t.Fatal(err)
	}
	out := tried{Item: s.row(ino)}
	if len(ops) > 0 {
		out.Attempts, out.NextTry, out.LastError = ops[0].Attempts, ops[0].NextTry, ops[0].LastError
	}
	return out
}

type writer struct {
	s   *stand
	ino stored.Ino
}

func (s *stand) writer(it stored.Item) writer {
	s.edits.Changes.AddWriter(it)
	s.open.add(it.Ino, 1)
	return writer{s, it.Ino}
}

func (w writer) write(off int64, data []byte) {
	w.s.t.Helper()
	if err := drivechanges.Edit(context.Background(), w.s.changes, w.s.row(w.ino).ID, func() error {
		return w.s.edits.Changes.Write(context.Background(), w.s.row(w.ino), off, data)
	}); err != nil {
		w.s.t.Fatalf("write %d at %d: %v", len(data), off, err)
	}
}

func (w writer) truncate(size int64) {
	w.s.t.Helper()
	if err := drivechanges.Edit(context.Background(), w.s.changes, w.s.row(w.ino).ID, func() error {
		return w.s.edits.Changes.Truncate(context.Background(), w.s.row(w.ino), size)
	}); err != nil {
		w.s.t.Fatalf("truncate to %d: %v", size, err)
	}
}

func (w writer) fsync() {
	w.s.t.Helper()
	if w.s.edits.Keeper.StateIf(w.ino) == nil {
		return
	}
	if err := w.s.edits.Changes.Sync(w.s.row(w.ino)); err != nil {
		w.s.t.Fatal(err)
	}
}

func (w writer) close() {
	w.s.open.add(w.ino, -1)
	w.s.edits.Changes.CloseWriter(w.ino)
}

func (s *stand) rename(path, to string) {
	s.t.Helper()
	it := s.item(path)
	if err := s.shown.Local(func(v database.Visible) error {
		return conflicts.Rename(v, it, filetree.Key(it.Parent), to, nil)
	}, it); err != nil {
		s.t.Fatal(err)
	}
}

func (s *stand) inDrive(path ...string) driveemulator.File {
	s.t.Helper()
	f, ok := s.emu.ByPath(path...)
	if !ok {
		s.t.Fatalf("Drive has not exactly one item under %q", path)
	}
	return f
}

func (s *stand) fromDrive(name string, content []byte) string {
	return s.emu.WriteFile(s.emu.Root(), name, content)
}

func md5Hex(b []byte) string {
	sum := md5.Sum(b)
	return hex.EncodeToString(sum[:])
}
