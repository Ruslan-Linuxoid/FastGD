package localedits

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func TestAHandOverUnderAnActionGoesPastAReadThatWaitsForIt(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		k := open(t)
		it := k.fromDrive(t, &inDrive{id: "1abc", content: []byte("in drive")})
		ctx := context.Background()
		walk, err := k.q.Acquire(ctx, false, actionqueue.Reseal, actionqueue.ResealList)
		if err != nil {
			t.Fatal(err)
		}
		file := actionqueue.File(uint64(it.Ino))
		part, err := walk.Child(ctx, actionqueue.FirstWrite, file)
		if err != nil {
			t.Fatal(err)
		}
		read := make(chan struct{})
		go func() {
			r, _ := k.q.Acquire(ctx, true, actionqueue.Read, file)
			r.Done()
			close(read)
		}()
		synctest.Wait()
		if err := k.Changes.MakeDirty(it, true, walk, time.Time{}); err != nil {
			t.Fatal(err)
		}
		part.Done()
		walk.Done()
		<-read
	})
}
