package filesystem

import (
	"context"
	"errors"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentsource"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localcontent"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivechanges"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/quota"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/sharedwithme"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/conflicts"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/recovery"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/saveover"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/upload"
)

func Open(ctx context.Context, opt Options, store *database.Store) (*FS, error) {
	if opt.Queue == nil {
		store.Close()
		return nil, errors.New("no action queue: the parts of the core order their actions in one")
	}
	opt.defaults()
	shared, err := sharedwithme.Open(store)
	if err != nil {
		store.Close()
		return nil, err
	}
	f, local, err := newFS(opt, store, shared)
	if err != nil {
		store.Close()
		return nil, err
	}
	f.conflicts = conflicts.New(conflicts.Options{
		Store: f.store.db, Cache: f.cache, Local: local, Edits: f.edits, Shown: f.shown, Opened: &f.handles,
		Log: opt.Log, Clock: opt.Clock, Drive: opt.Drive, Seals: f.seals.Kept, Queue: opt.Queue,
	}, opt.Fault)
	f.swaps = saveover.Pass{Store: f.store.db, Recorder: f.edits.Recorder, Shown: f.shown, Handles: &f.handles,
		Log: opt.Log, Tries: &saveover.Tries{}}
	f.up = upload.New(upload.Options{Store: f.store.db, Cache: f.cache, Local: local, Edits: f.edits,
		Seals: f.seals, Limits: f.limits,
		Shown: f.shown, Conflicts: f.conflicts, Opened: &f.handles, Drive: opt.Drive, Clock: opt.Clock, Log: opt.Log,
		ResumableFrom: opt.Tune.ResumableFrom, TransferTime: opt.TransferTime, Queue: opt.Queue,
		LeastBackoff: opt.Tune.LeastBackoff, Chunk: opt.Fault})

	f.changes = drivechanges.New(drivechanges.Options{Store: f.store.db, Cache: f.cache, Edits: f.edits, Seals: f.seals,
		Limits: f.limits, Shown: f.shown, Conflicts: f.conflicts, Trust: f.trust, Drive: opt.Drive,
		FieldsMark: opt.FieldsMark, Clock: opt.Clock, Log: opt.Log, Queue: opt.Queue,
		PollEvery: opt.Tune.PollEvery, ResealSpread: opt.Tune.ResealSpread, ReadOnly: opt.ReadOnly}, opt.Fault)
	for _, step := range f.startup(ctx) {
		f.log.Debug("startup", "step", step.name)
		if err := step.run(); err != nil {

			f.limits.SignedOut(err)
			f.Close()
			return nil, err
		}
	}
	f.net = watchNetwork(opt.Drive.Reconnects(), f.reconnected)
	f.seals.Kept.DropStale(store)
	return f, nil
}

func newFS(opt Options, db *database.Store, shared *sharedwithme.List) (*FS, *localcontent.Content, error) {
	store := store{db, shared}
	f := &FS{state: &state{
		trust: recovery.NewTrust(opt.CacheDir, opt.Log),
		opt:   opt, store: store, log: opt.Log,
		limits: quota.New(db, opt.Clock, opt.Limits, opt.Log),
		shown:  kernelview.New(filetree.New(db), opt.Log),
	}}
	newParts(f)
	if opt.Fault != nil {
		f.shown.Hold(opt.Fault)
	}
	var err error
	if f.seals, err = encryption.NewPolicy(db, opt.Seal, opt.Queue, opt.CacheDir, opt.FieldsMark, opt.Log); err != nil {
		return nil, nil, err
	}
	f.source = contentsource.New(contentsource.Options{Drive: opt.Drive, Store: db, Seals: f.seals, Limits: f.limits,
		Clock: opt.Clock, Log: opt.Log})
	f.cache, err = contentcache.New(contentcache.Options{
		Dir:     ContentDir(opt.CacheDir),
		Records: db.Content(), Queue: opt.Queue, Source: f.source, Log: opt.Log,

		Size: opt.CacheSize, Share: opt.PrefetchShare, TransferTime: opt.TransferTime,
		Disk: opt.Room.Disk, MinLimit: opt.Room.MinLimit, MinFree: opt.Room.MinFree,
		Clock:    opt.Clock,
		MaxSpeed: opt.Drive.Speed().Download,
		HoleUnit: opt.HoleUnit,
		Tell:     f.limits,
	})
	if err != nil {
		return nil, nil, err
	}
	local := localcontent.New(f.cache.Slots())
	f.edits = localedits.Open(localedits.Options{
		Disk: f.cache, Local: local, Store: db.Local(), Marks: db.Local(), Drive: opt.Drive, Source: f.source,
		Clock: opt.Clock, Log: opt.Log, Queue: opt.Queue, Quota: f.limits, Shown: f.shown,
	}, opt.Fault)
	return f, local, nil
}

func (f *FS) TakeKey(text string) (taken bool, err error) { return encryption.Take(f.seals, text) }
