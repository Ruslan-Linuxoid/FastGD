package filesystem

import (
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/conflicts"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/recovery"
)

func (f *files) restore() error { return recovery.Restore(f.store.db, restorer{f}, f.opt.Clock, f.log) }

type restorer struct{ f *files }

func (r restorer) Create(dir stored.Item, name string, kind drivekinds.Kind) (stored.Item, error) {
	return r.f.create(uint64(dir.Ino), name, kind)
}

func (r restorer) TakeContent(src string, it stored.Item, now time.Time, over bool) error {
	return r.f.edits.Restore(it, src, now, over)
}

func (r restorer) Lost(l lostfound.Restored) error { return r.f.conflicts.Lost().RestoreLost(l) }

func ShelveSteps() []string { return lostfound.ShelveSteps() }

const TakeRemoteStep = conflicts.TakeRemoteStep

func RestoreSteps() []string { return lostfound.RestoreSteps() }

const OpenStep = "before open"

const StrandedStep = conflicts.StrandedStep

func (f *lookup) killed(step string) error {
	if f.opt.Fault == nil {
		return nil
	}
	return f.opt.Fault(step)
}
