package upload_test

import (
	"context"
	"strconv"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/upload"
)

const sessionFrom = 1 << 20

func (s *stand) smallSessions() { s.sessionFrom = sessionFrom }

const sealingTail = -1

func (s *stand) chunkHook() *func(from int64) {
	hook := new(func(from int64))
	s.chunk = func(step string) error {
		if *hook == nil {
			return nil
		}
		from := int64(sealingTail)
		if step != upload.Sealing {
			from, _ = strconv.ParseInt(step, 10, 64)
		}
		(*hook)(from)
		return nil
	}
	return hook
}

func (s *stand) upToFirstChunk(content []byte) {
	s.t.Helper()
	cut := false
	s.chunk = func(step string) error {
		if !cut && step != upload.Sealing && step != "0" && s.emu.SessionBytes() > 0 {
			cut = true
			s.emu.SetOffline(true)
		}
		return nil
	}
	s.start()
	s.writeFile("", "f.bin", content)
	s.clock.Advance(20 * time.Minute)
	s.round()
	s.emu.SetOffline(false)
	if held := s.emu.SessionBytes(); !cut || held == 0 || held >= int64(len(content)) {
		s.t.Fatalf("scenario not built: cut %v, Drive holds %d of %d bytes of the session, after %+v", cut, held,
			len(content), s.uploadsSeen())
	}
}

func (s *stand) chunksUpTo(held int64) []int64 {
	s.t.Helper()
	s.clock.Advance(20 * time.Minute)
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		s.roundIn(ctx)
		close(done)
	}()
	testenv.WaitUntil(s.t, func() bool { return s.emu.SessionBytes() >= held })
	stop()
	<-done
	return s.uploadsSeen().sizes
}
