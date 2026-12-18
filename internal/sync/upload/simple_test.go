package upload_test

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

const realSessionFrom = 100 << 20

type uploadRequests struct {
	sessions, status, simple int
	chunks                   []int64
	sizes                    []int64
}

func (s *stand) uploadsSeen() uploadRequests {
	s.t.Helper()
	var u uploadRequests
	for _, r := range s.emu.Requests() {
		if !strings.HasPrefix(r.Path, "/upload/") {
			continue
		}
		switch {
		case r.Method == http.MethodPut && strings.HasPrefix(r.ContentRange, "bytes */"):
			u.status++
		case r.Method == http.MethodPut:
			var from, to, size int64
			if _, err := fmt.Sscanf(r.ContentRange, "bytes %d-%d/%d", &from, &to, &size); err != nil {
				s.t.Fatalf("chunk with Content-Range %q", r.ContentRange)
			}
			u.chunks = append(u.chunks, from)
			u.sizes = append(u.sizes, to-from+1)
		case r.Query.Get("uploadType") == "resumable":
			u.sessions++
		default:
			u.simple++
		}
	}
	return u
}

func TestOnlyFilesFrom100MiBGoInASession(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		small := testenv.RandomBytes(realSessionFrom-1, 50)
		s.writeFile("", "small.bin", small)
		s.uploadAll()
		if u := s.uploadsSeen(); u.simple != 1 || u.sessions != 0 {
			t.Fatalf("a file of a byte less than 100 MiB went up as %+v, want one simple upload", u)
		}
		if !bytes.Equal(s.inDrive("small.bin").Content, small) {
			t.Fatal("the file went up different")
		}

		s.emu.ResetRequests()
		big := testenv.RandomBytes(realSessionFrom, 51)
		s.writeFile("", "big.bin", big)
		s.uploadAll()
		if u := s.uploadsSeen(); u.simple != 0 || u.sessions != 1 || len(u.chunks) == 0 {
			t.Fatalf("a file of 100 MiB went up as %+v, want one session", u)
		}
		if !bytes.Equal(s.inDrive("big.bin").Content, big) {
			t.Fatal("the file went up different")
		}
	})
}

func TestCutSimpleUploadGoesAgainWhole(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		content := testenv.RandomBytes(6<<20, 80)
		it := s.writeFile("", "f.bin", content)
		s.emu.Uploads.CutSimpleUploads(1, 1<<20)
		s.uploadAll()
		if u := s.uploadsSeen(); u.simple != 2 || u.sessions != 0 {
			t.Fatalf("a simple upload cut after 1 MiB went as %+v, want it twice whole", u)
		}
		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("the file went up different")
		}

		s.emu.ResetRequests()
		w := s.writer(s.row(it.Ino))
		w.write(3<<20, []byte("changed"))
		w.close()
		copy(content[3<<20:], "changed")
		s.emu.Uploads.CutSimpleUploads(1, 2<<20)
		s.uploadAll()
		if u := s.uploadsSeen(); u.simple != 2 || u.sessions != 0 {
			t.Fatalf("an update cut after 2 MiB went as %+v, want it twice whole", u)
		}
		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("the changed file went up different")
		}
	})
}

func TestFilesAroundTheHeldTailGoUpWhole(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		for i, size := range []int{0, 1, 256 << 10, 256<<10 + 1, 512 << 10, 512<<10 + 1} {
			name := fmt.Sprintf("f%d.bin", size)
			content := testenv.RandomBytes(size, uint64(700+i))
			s.writeFile("", name, content)
			s.uploadAll()
			if f := s.inDrive(name); !bytes.Equal(f.Content, content) {
				t.Fatalf("a file of %d bytes went up as %d bytes of other content", size, len(f.Content))
			}
		}
	})
}
