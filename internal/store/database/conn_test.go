package database

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestATransactionWaitsForTheWriterNoLongerThanTheConnWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := openTest(t)
		release, held := make(chan struct{}), make(chan struct{})
		go func() {
			_ = s.InTx("hold", func(Tx) error {
				close(held)
				<-release
				return nil
			})
		}()
		<-held
		start := time.Now()
		err := s.InTx("wait", func(Tx) error { return nil })
		if !errors.Is(err, errConnWait) {
			t.Fatalf("the waiting transaction ended with %v, want errConnWait", err)
		}
		if waited := time.Since(start); waited != connWait {
			t.Fatalf("it waited %v, want %v", waited, connWait)
		}
		close(release)
		synctest.Wait()
		if err := s.InTx("after", func(Tx) error { return nil }); err != nil {
			t.Fatalf("the writer did not come free after the hold ended: %v", err)
		}
	})
}
