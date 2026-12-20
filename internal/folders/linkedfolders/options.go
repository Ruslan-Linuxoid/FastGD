package linkedfolders

import (
	"cmp"
	"log/slog"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/foldercopy"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/modeswitch"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type Options struct {
	Dir string

	MountPoint string

	Root bool

	Helper  modeswitch.Binder
	Steps   foldercopy.StepTaker
	Watcher foldercopy.Watcher

	Mounts Mounts

	Journal modeswitch.Journal

	SwitchFault func(step string) error
	Log         *slog.Logger

	Clock clock.Clock

	Queue *actionqueue.Queue

	CopyEvery time.Duration
}

type Mounts interface {
	modeswitch.Mounts
	Top(dir string) (mounttable.Mount, error)
}

func (o Options) copyEvery() time.Duration { return cmp.Or(o.CopyEvery, defaultCopyEvery) }

func (o Options) clock() clock.Clock { return cmp.Or[clock.Clock](o.Clock, clock.Real{}) }
