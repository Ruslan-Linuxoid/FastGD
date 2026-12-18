package upload_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestARenameUndoneWhileItWaitsSendsNothing(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		folder := s.emu.Put(driveemulator.File{Name: "d", MimeType: driveemulator.MimeFolder,
			Parents: []string{s.emu.Root()}})
		s.start()
		for _, name := range []string{"1", "2", "3", "4"} {
			s.writeFile("", name, []byte(name))
		}
		s.clock.Advance(time.Minute)
		release := s.emu.HoldUploads()
		rounds := make(chan struct{}, 2)
		round := func() {
			s.round()
			rounds <- struct{}{}
		}
		go round()
		testenv.WaitUntil(t, func() bool { return s.emu.UploadsWaiting() == 4 })
		s.rename("d", "d2")
		s.clock.Advance(time.Minute)
		s.emu.ResetRequests()
		go round()
		ino := s.item("d2").Ino
		testenv.WaitUntil(t, func() bool {
			ops, err := s.Rows().Ops(ino)
			return err == nil && len(ops) == 1 && ops[0].State == stored.OpSending
		})
		s.rename("d2", "d")
		release()
		<-rounds
		<-rounds
		s.uploadAll()
		for _, r := range s.emu.Requests() {
			if r.Method == http.MethodPatch && strings.Contains(r.Path, folder) {
				t.Fatalf("the folder whose rename was undone went to Drive: %s %s", r.Method, r.Path)
			}
		}
		if f, _ := s.emu.Get(folder); f.Name != "d" {
			t.Fatalf("the folder is %q in Drive, want d", f.Name)
		}
	})
}
