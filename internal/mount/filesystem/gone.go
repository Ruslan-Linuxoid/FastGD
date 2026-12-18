package filesystem

import "context"

func (f *FS) readGone(ctx context.Context) {
	for _, r := range f.source.DueReadings() {
		f.work.bg.Go(func() {
			err := f.changes.ReadAnew(ctx, r.ID())
			f.source.ReadingDone(r, err, ctx.Err() != nil)
		})
	}
}
