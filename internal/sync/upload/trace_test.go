package upload_test

import (
	"bytes"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func (s *stand) traces() []string {
	left, _ := filepath.Glob(filepath.Join(s.dir, "sealed", "*.sent"))
	return left
}

func (s *stand) editAt(content []byte, text string) {
	s.t.Helper()
	w := s.writer(s.item("f.bin"))
	w.write(1<<20, []byte(text))
	w.fsync()
	w.close()
	copy(content[1<<20:], text)
}

func TestARefusedUploadLeavesNoTraceAfterTheNextIsRecorded(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		content := s.startWith(3<<20, 87)
		s.editAt(content, "edit")
		var refused atomic.Int32
		s.emu.SetUploadFault(func(name string) int {
			if name == "f.bin" && refused.Add(1) == 1 {
				return 400
			}
			return 0
		})
		s.later()
		if refused.Load() == 0 {
			t.Fatal("scenario not built: no upload was refused")
		}
		if len(s.traces()) == 0 {
			t.Fatal("scenario not built: the refused upload left no trace")
		}
		s.editAt(content, "EDIT")
		s.uploadAll()
		if !bytes.Equal(s.inDrive("f.bin").Content, content) {
			t.Fatal("Drive does not hold the last write")
		}
		if _, err := s.at(lostDir + "/f.bin"); err == nil {
			t.Fatal("the file went to Lost and Found")
		}
		if left := s.traces(); len(left) > 0 {
			t.Fatalf("traces stay after the uploads were recorded: %v", left)
		}
	})
}
