package filesystem

import (
	"log/slog"
	"strconv"
	"sync/atomic"
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentsource"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivechanges"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/quota"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/conflicts"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/recovery"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/saveover"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/upload"
)

func DBPath(cacheDir string) string { return recovery.DBPath(cacheDir) }

func ContentDir(cacheDir string) string { return recovery.ContentDir(cacheDir) }

type FS struct {
	*state

	look lookup

	Nodes *nodes

	Files *files

	Names *names
}

type lookup struct{ *state }

type nodes struct {
	*state

	look lookup
}

type files struct {
	*state

	look lookup
}

type names struct {
	*state

	look lookup
}

func newParts(f *FS) {
	f.look = lookup{f.state}
	f.Nodes = &nodes{state: f.state, look: f.look}
	f.Files = &files{state: f.state, look: f.look}
	f.Names = &names{state: f.state, look: f.look}
}

type state struct {
	limits *quota.Quota

	opt   Options
	store store
	cache *contentcache.Cache

	edits   *localedits.Files
	log     *slog.Logger
	handles kernelview.Handles[handle]

	shown *kernelview.View

	noRoom atomic.Bool

	conflicts *conflicts.Resolver

	swaps saveover.Pass

	changes *drivechanges.Changes

	up *upload.Uploads

	work gate

	source *contentsource.Source

	seals *encryption.Policy

	closed atomic.Bool

	net netWatch

	trust *recovery.Trust
}

func (f *FS) Close() error {
	wasClosed := f.closed.Swap(true)
	if !wasClosed {
		f.net.end()
	}
	f.cache.Close()
	if !wasClosed {
		f.limits.SaveUsage(f.opt.Drive.TakeUsage())
	}
	f.shown.Wait()
	f.shown.Stop()
	return f.store.db.Close()
}

func (f *FS) Distrusted() <-chan struct{} { return f.trust.Distrusted() }

func (f *FS) KernelView() *kernelview.View { return f.shown }

func (f *lookup) eio(op string, err error, kv ...any) error {
	f.log.Error(op, append(kv, "err", err)...)
	return syscall.EIO
}

func (f *FS) recountByUnit() error {
	now := strconv.FormatInt(sparse.HoleUnit(), 10)
	had, told, err := f.store.db.GetState(statekeys.HoleUnit)
	if err != nil {
		return err
	}
	if !told {

		had = "4096"
	}
	if had != now {
		pieces, err := f.store.db.Content().CachedPieces()
		if err != nil {
			return err
		}
		dropped := map[stored.Ino]bool{}
		for _, p := range pieces {
			if dropped[p.Ino] {
				continue
			}
			dropped[p.Ino] = true
			if err := f.cache.Invalidate(p.Ino, p.ID); err != nil {
				return err
			}
		}
		f.log.Warn("the cache counts by another unit of holes than its records were made by: the cached content of clean "+
			"files is dropped", "was", had, "unit", now, "files", len(dropped))
	}
	if told && had == now {
		return nil
	}
	return f.store.db.SetState(statekeys.HoleUnit, now)
}
