package quota

import (
	"errors"
	"runtime"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

func heldWrites(t *testing.T, store *database.Store, release <-chan struct{}) <-chan error {
	t.Helper()
	held, done := make(chan struct{}), make(chan error, 1)
	go func() {
		done <- store.InTx("held", func(database.Tx) error {
			close(held)
			<-release
			return errors.New("let go")
		})
	}()
	<-held
	return done
}

func TestTheEndOfARefusalWhileItIsRecordedLeavesTheRecordAsTheDaemonHolds(t *testing.T) {
	t.Parallel()
	q, store, _ := stand(t)
	for range 10 {
		release := make(chan struct{})
		held := heldWrites(t, store, release)
		refused, accepted := make(chan struct{}), make(chan struct{})
		go func() { q.Refuse("Drive answered that its storage is full"); close(refused) }()
		for q.refused.Load() == nil {
			runtime.Gosched()
		}
		go func() { q.AcceptedBytes(1); close(accepted) }()

		for i := 0; i < 10000 && q.refused.Load() != nil; i++ {
			runtime.Gosched()
		}
		close(release)
		if err := <-held; err == nil {
			t.Fatal("the held transaction went through")
		}
		<-refused
		<-accepted
		_, kept, err := store.GetState(statekeys.UploadsRefused)
		if err != nil || kept != (q.refused.Load() != nil) {
			t.Fatalf("the database keeps a refusal of uploads %v, the daemon holds %v: %v", kept,
				q.refused.Load() != nil, err)
		}
	}
}
