package upload

import "context"

func (f *Uploads) SyncNow(ctx context.Context) (left int, err error) {
	f.flushOpenFiles()

	if err := f.rows.hurry(); err != nil {
		return 0, err
	}
	for ctx.Err() == nil {

		if err := f.edits.Changes.SkipDelays(); err != nil {
			return 0, err
		}

		if f.syncRound(ctx) > 0 {
			continue
		}
		if f.queue.idle() {
			break
		}

		if err := f.actions.Idle(ctx); err != nil {
			return 0, err
		}
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return f.rows.CountOps()
}

func (f *Uploads) flushOpenFiles() {
	for _, ino := range f.edits.Keeper.Busy(f.clock.Now(), EmptyIdle) {
		it, err := f.store.ByIno(ino)
		if err != nil {
			continue
		}
		if err := f.edits.Changes.Sync(it); err != nil {
			f.log.Warn("flush a file for the sync asked for", "id", it.ID, "err", err)
		}
	}
}
