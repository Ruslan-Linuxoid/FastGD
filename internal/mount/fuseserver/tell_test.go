package fuseserver

import (
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/kernelview"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestTheBatchesToldToTheKernelAtOnceStayWithinTheBound(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		view := kernelview.New(nil, slog.New(slog.DiscardHandler))
		defer view.Stop()
		var mu sync.Mutex
		going, most, told := 0, 0, 0
		free := make(chan struct{})
		tellWith(view, func(kernelview.Note) {
			mu.Lock()
			going++
			most = max(most, going)
			mu.Unlock()
			<-free
			mu.Lock()
			going--
			told++
			mu.Unlock()
		})
		const batches = tellers + 10
		for i := range batches {
			view.Named(stored.Ino(i+1), "a")
		}
		synctest.Wait()
		if most != tellers {
			t.Fatalf("%d batches went to the kernel at once, want %d", most, tellers)
		}
		close(free)
		view.Wait()
		if told != batches {
			t.Fatalf("%d batches were told, want %d", told, batches)
		}
	})
}
