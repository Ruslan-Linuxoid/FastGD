package drivechanges_test

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

const (
	sealKey = "fastgdSealFolder"
	walkKey = "fastgdSealWalk"
)

func (s *stand) sealing() {
	s.t.Helper()
	path := filepath.Join(s.t.TempDir(), "seal.key")
	if err := encryption.Generate(path); err != nil {
		s.t.Fatal(err)
	}
	key, err := encryption.Load(path)
	if err != nil {
		s.t.Fatal(err)
	}
	s.key = key
}

func (s *stand) markToSeal(id string) {
	s.emu.Update(id, func(f *driveemulator.File) { f.AppProperties = map[string]string{sealKey: "1"} })
}

func (s *stand) switchSeal(id string, on bool) error {
	if err := s.SwitchSeal(context.Background(), id, on); err != nil {
		return err
	}
	s.ResealSwitched(context.Background())
	return nil
}

func (s *stand) sealedBy(id string) string { return s.seals.SealedBy(stored.Item{Parent: id}) }

func (s *stand) walkOf(id string) string {
	f, _ := s.emu.Get(id)
	return f.AppProperties[walkKey]
}

func TestAMarkTakenOffAndPutBackDuringAPollStays(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.sealing()
		folder := s.emu.Mkdir(s.emu.Root(), "Sealed")
		s.start()
		s.poll()
		if err := s.switchSeal(folder, true); err != nil {
			t.Fatal(err)
		}
		s.poll()
		asked, answered := make(chan struct{}), make(chan struct{})
		serve, release := make(chan struct{}), make(chan struct{})
		var held atomic.Bool
		s.serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, "/changes") || held.Swap(true) {
				s.emu.ServeHTTP(w, r)
				return
			}
			close(asked)
			<-serve
			rec := httptest.NewRecorder()
			s.emu.ServeHTTP(rec, r)
			close(answered)
			<-release
			maps.Copy(w.Header(), rec.Header())
			w.WriteHeader(rec.Code)
			_, _ = w.Write(rec.Body.Bytes())
		}))
		polled := make(chan error, 1)
		go func() { polled <- s.PollChanges(context.Background()) }()
		<-asked
		if err := s.switchSeal(folder, false); err != nil {
			t.Fatal(err)
		}

		close(serve)
		<-answered
		if err := s.switchSeal(folder, true); err != nil {
			t.Fatal(err)
		}
		close(release)
		if err := <-polled; err != nil {
			t.Fatal(err)
		}
		if s.sealedBy(folder) != folder {
			t.Fatal("the poll that read the folder unmarked wrote it so over the mark put back")
		}
	})
}

func TestAMarkWaitsForAnApplicationOfAPoll(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.sealing()
		folder := s.emu.Mkdir(s.emu.Root(), "New")
		s.start()
		s.poll()
		apply, err := s.queue.Acquire(context.Background(), false, actionqueue.Apply, actionqueue.DriveToken)
		if err != nil {
			t.Fatal(err)
		}
		marked := make(chan error, 1)
		go func() { marked <- s.seals.Mark(context.Background(), s.drive, folder) }()
		synctest.Wait()
		select {
		case err := <-marked:
			apply.Done()
			t.Fatalf("the mark went beside an application of a poll: %v", err)
		default:
		}
		apply.Done()
		if err := <-marked; err != nil {
			t.Fatal(err)
		}
	})
}

func TestAPollReadsTheMarkOfTheRootFromTheRoot(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		s.markToSeal(s.emu.Root())

		token, err := s.drive.StartPageToken(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if err := s.store.SetState(statekeys.ChangesToken, token); err != nil {
			t.Fatal(err)
		}
		s.poll()
		if s.sealedBy(s.emu.Root()) == "" {
			t.Fatal("the mark to seal of the root is not read by a poll")
		}
	})
}

func TestAMarkOfANewFolderDuringAPollIsKept(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.sealing()
		s.start()
		folder := s.emu.Mkdir(s.emu.Root(), "New")
		s.poll()
		s.emu.Update(folder, func(f *driveemulator.File) { f.Name = "Renamed" })
		gate := s.heldChanges()
		polled := make(chan error, 1)
		go func() { polled <- s.PollChanges(context.Background()) }()
		<-gate.read
		marked := make(chan error, 1)
		go func() { marked <- s.seals.Mark(context.Background(), s.drive, folder) }()

		select {
		case <-gate.marked:
		case <-time.After(2 * time.Second):
		}
		close(gate.release)
		if err := <-polled; err != nil {
			t.Fatal(err)
		}
		if err := <-marked; err != nil {
			t.Fatal(err)
		}
		if s.sealedBy(folder) != folder {
			t.Fatal("the mark of the new folder is lost to the poll that read it before the mark")
		}
	})
}

type changesGate struct {
	read, marked, release chan struct{}
}

func (s *stand) heldChanges() changesGate {
	g := changesGate{read: make(chan struct{}), marked: make(chan struct{}), release: make(chan struct{})}
	var held, seen atomic.Bool
	s.serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch && !seen.Swap(true) {
			close(g.marked)
		}
		if !strings.HasSuffix(r.URL.Path, "/changes") || held.Swap(true) {
			s.emu.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		s.emu.ServeHTTP(rec, r)
		close(g.read)
		<-g.release
		maps.Copy(w.Header(), rec.Header())
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
	}))
	return g
}

func TestAVersionFromDriveWhileStoppedIsSealedAnew(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.sealing()
		s.markToSeal(s.emu.Root())
		s.start()
		s.poll()
		s.emu.WriteFile(s.emu.Root(), "w.txt", []byte("from the web while stopped"))
		s.restart()
		s.poll()
		it, now := s.mustAt("w.txt"), time.Now()
		if !it.Dirty || !it.ResealOnly || !it.UploadAfter.After(now) || it.UploadAfter.After(now.Add(time.Minute)) {
			t.Fatalf("the version from Drive is dirty=%v, reseal alone %v, due %v at %v; want it due within a minute",
				it.Dirty, it.ResealOnly, it.UploadAfter, now)
		}
	})
}
