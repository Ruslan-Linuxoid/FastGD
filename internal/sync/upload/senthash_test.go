package upload_test

import (
	"bytes"
	"os"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func TestTheHashOfAnUploadIsOfTheBytesItSent(t *testing.T) {
	t.Parallel()
	onStand(t, func(_ *testing.T, s *stand) {
		s.start()
		content := testenv.RandomBytes(300000, 32)
		changed := bytes.Clone(content)
		changed[len(changed)/2] ^= 1
		ino := s.writeFile("", "f.bin", testenv.RandomBytes(300000, 33)).Ino
		s.round()
		id := s.row(ino).ID
		s.clock.Advance(time.Minute)
		s.rewrite("f.bin", content)
		s.emu.SetUploadFault(func(name string) int {
			if name == "f.bin" {
				if err := os.WriteFile(s.cache.Path(id), changed, 0o600); err != nil {
					s.t.Error(err)
				}
			}
			return 0
		})
		s.round()
		s.emu.SetUploadFault(nil)
		if f, ok := s.emu.Get(id); !ok || !bytes.Equal(f.Content, content) {
			s.t.Fatal("scenario not built: Drive does not hold the content sent")
		}
		s.emu.ResetRequests()
		s.clock.Advance(time.Minute)
		s.rewrite("f.bin", content)
		s.round()
		if c, _ := s.uploads(); c != 0 {
			s.t.Fatalf("the content Drive took, saved again, went %d times: the hash of the upload is not of what it sent",
				c)
		}
	})
}
