package drivechanges_test

import (
	"context"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func (s *stand) sealQueued() {
	s.t.Helper()
	s.sealing()
	for _, name := range []string{"A", "B"} {
		s.emu.WriteFile(s.emu.Mkdir(s.emu.Root(), name), strings.ToLower(name)+".txt", []byte("open "+name))
	}
	s.start()
	s.poll()
}

func TestASealChangeDuringAWalkKeepsItsFolder(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.sealQueued()
		a, b := s.mustAt("A"), s.mustAt("B")

		read, err := s.queue.Acquire(context.Background(), false, actionqueue.Read,
			actionqueue.File(uint64(s.mustAt("A/a.txt").Ino)))
		if err != nil {
			t.Fatal(err)
		}
		errs := make(chan error, 2)
		go func() { errs <- s.switchSeal(a.ID, true) }()
		synctest.Wait()
		go func() { errs <- s.switchSeal(b.ID, true) }()
		synctest.Wait()

		if list, _, err := s.store.GetState(statekeys.SealSwitch); err != nil || strings.Contains(list, b.ID) {
			t.Fatalf("while the walk of A goes the list is %q, %v; want the change of B to wait for it", list, err)
		}
		read.Done()
		for range 2 {
			if err := <-errs; err != nil {
				t.Fatal(err)
			}
		}
		list, _, err := s.store.GetState(statekeys.SealSwitch)
		if err != nil || !strings.Contains(list, b.ID) {
			t.Fatalf("after the walk the list of the folders to seal is %q, %v; want B in it", list, err)
		}
		if it := s.mustAt("B/b.txt"); !it.Dirty || !it.ResealOnly {
			t.Fatalf("the file of B is dirty=%v, reseal alone %v; want it on its way sealed", it.Dirty, it.ResealOnly)
		}
	})
}

func TestAWalkLeftByAStopGoesOnAtTheFirstPoll(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.sealQueued()

		if err := s.SwitchSeal(context.Background(), s.mustAt("A").ID, true); err != nil {
			t.Fatal(err)
		}
		s.restart()
		if it := s.mustAt("A/a.txt"); it.Dirty {
			t.Fatal("a file went to Drive anew before the first poll read the tree")
		}
		s.poll()
		if it := s.mustAt("A/a.txt"); !it.Dirty || !it.ResealOnly {
			t.Fatalf("after the first poll the file of A is dirty=%v, reseal alone %v; want it on its way sealed",
				it.Dirty, it.ResealOnly)
		}
	})
}

func TestTheMarkOfAWalkIsRenewedBesideTheWalk(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.sealing()
		vault := s.emu.Mkdir(s.emu.Root(), "Vault")
		s.emu.WriteFile(vault, "a.txt", []byte("open"))
		s.start()
		s.poll()

		if err := s.switchSeal(vault, true); err != nil {
			t.Fatal(err)
		}
		first := s.walkOf(vault)

		walk, err := s.queue.Acquire(context.Background(), false, actionqueue.Reseal, actionqueue.ResealList)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(6 * time.Minute)
		polled := make(chan struct{})
		go func() {
			s.poll()
			close(polled)
		}()
		synctest.Wait()
		renewed := s.walkOf(vault)
		walk.Done()
		<-polled
		if first == "" || renewed == first {
			t.Fatalf("the mark of the walk was %q and is %q beside the walk; want it renewed", first, renewed)
		}
	})
}

func TestTheMarkOfAWalkGoesOffAtTheEndOfTheWalk(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.sealing()
		vault := s.emu.Mkdir(s.emu.Root(), "Vault")
		s.start()
		s.poll()
		var walked atomic.Bool
		s.serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPatch {
				s.emu.ServeHTTP(w, r)
				if s.walkOf(vault) != "" {
					walked.Store(true)
				}
				return
			}
			s.emu.ServeHTTP(w, r)
		}))
		if err := s.switchSeal(vault, true); err != nil {
			t.Fatal(err)
		}
		if !walked.Load() {
			t.Fatal("scenario not built: the walk wrote no mark")
		}
		f, _ := s.emu.Get(vault)
		if mark := f.AppProperties[walkKey]; mark != "" || f.AppProperties[sealKey] != "1" {
			t.Fatalf("after the walk the folder carries the mark of a walk %q, the mark to seal %q",
				mark, f.AppProperties[sealKey])
		}
	})
}
