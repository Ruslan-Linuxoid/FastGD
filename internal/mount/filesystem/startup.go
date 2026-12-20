package filesystem

import (
	"context"
	"strconv"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivechanges"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

type step struct {
	name string
	run  func() error
}

func (f *FS) startup(ctx context.Context) []step {
	return []step{

		{"read the refusal of uploads kept", f.limits.LoadRefusal},
		{"keep the mode of writes for status", func() error {
			return f.store.db.SetState(statekeys.ReadOnly, strconv.FormatBool(f.ReadOnly()))
		}},

		{"load the tree from Drive", func() error {
			_, loaded, err := f.store.db.GetState(statekeys.Loaded)
			if err != nil || loaded {
				return err
			}
			return drivechanges.LoadTree(ctx, f.changes, f.opt.Tune.LeastBackoff)
		}},

		{"drop the clean content counted by another unit of holes", f.recountByUnit},

		{"finish the moves into Lost and Found", f.conflicts.Lost().Resume},
		{"finish the swaps of content", f.edits.Recorder.Unswap},

		{"drop the fileIds the cache holds content under",
			func() error { return filetree.New(f.store.db).DropIDs(f.cache.Holds) }},
		{"count the content no item has", f.cache.CountStrays},

		{"restore what the state set aside had not sent", f.Files.restore},

		{"requeue the operations that were being sent", func() error { return f.up.Rows().RequeueSending() }},
		{"give the waiting items their operations", f.up.Rows().SeedOps},

		{"take up the files changed here", f.edits.Recover},

		{"forget the items trashed before they went to Drive", f.Names.forgetUnsent},

		{"read the tree anew if the fields asked of Drive are others", func() error { return f.changes.RereadTree(ctx) }},

		{"read the quota kept", f.loadQuota},
		{"read the refusal of downloads kept", f.limits.LoadDownloadRefusal},
	}
}
