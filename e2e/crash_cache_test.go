//go:build e2e

package e2e

import (
	"bytes"
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
)

func (d *daemon) contentDU() int64 {
	var n int64
	asService(d.t, "the content is in the cache of the service", func() {
		_ = filepath.WalkDir(filesystem.ContentDir(d.cache), func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil
			}
			var st syscall.Stat_t
			if syscall.Stat(p, &st) == nil {
				n += st.Blocks * 512
			}
			return nil
		})
	})
	return n
}

func (d *daemon) requireCachedIsDrives(seed uint64) {
	d.t.Helper()
	asService(d.t, "the database and the content are in the cache of the service", func() {
		d.requireCachedIsDrivesAsService(seed)
	})
}

func (d *daemon) requireCachedIsDrivesAsService(seed uint64) {
	d.t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(d.cache, "meta.db")+"?mode=ro")
	if err != nil {
		d.t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.QueryContext(d.t.Context(),
		`SELECT i.id, p.off, p.len FROM pieces p JOIN items i ON i.ino = p.ino WHERE i.dirty = 0`)
	if err != nil {
		d.t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var off, n int64
		if err := rows.Scan(&id, &off, &n); err != nil {
			d.t.Fatal(err)
		}
		d.requirePieceIsDrives(seed, id, off, n)
	}
	if err := rows.Err(); err != nil {
		d.t.Fatal(err)
	}
}

func (d *daemon) requirePieceIsDrives(seed uint64, id string, off, n int64) {
	d.t.Helper()
	in, ok := d.emu.Get(id)
	if !ok || off+n > int64(len(in.Content)) {
		d.t.Fatalf("seed %d: the database records a piece of %s at %d+%d that Drive has no bytes for", seed, id, off, n)
	}
	fd, err := os.Open(contentcache.PathIn(filesystem.ContentDir(d.cache), id))
	if err != nil {
		d.t.Fatalf("seed %d: a piece of %s is recorded and its file is not there: %v", seed, id, err)
	}
	got := make([]byte, n)
	_, err = fd.ReadAt(got, off)
	fd.Close()
	if err != nil {
		d.t.Fatalf("seed %d: the piece of %s at %d+%d recorded as cached does not read: %v", seed, in.Name, off, n, err)
	}
	if !bytes.Equal(got, in.Content[off:off+n]) {
		d.t.Fatalf("seed %d: the piece of %s at %d+%d recorded as cached does not hold Drive's bytes: the bytes differ",
			seed, in.Name, off, n)
	}
}
