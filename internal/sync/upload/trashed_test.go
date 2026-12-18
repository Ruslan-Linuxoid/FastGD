//go:build testhooks

package upload_test

import (
	"bytes"
	"errors"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits"
)

func TestUploadNotRecordedOfAFileTrashedSinceIsSettled(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		content := s.startWith(3<<20, 600)
		it := s.item("f.bin")
		w := s.writer(it)
		w.write(1<<20, []byte("edit"))
		w.close()
		copy(content[1<<20:], "edit")
		fails := 1
		s.edits.BeforeRecord(func() error {
			if fails > 0 {
				fails--
				return errors.New("the database is busy")
			}
			return nil
		})
		s.later()
		if !bytes.Equal(s.inDrive("f.bin").Content, content) || !s.row(it.Ino).Dirty {
			t.Fatal("scenario not built: Drive did not take the upload, or the database recorded it")
		}
		s.remove("f.bin")
		s.uploadAll()
		if f, _ := s.emu.Get(it.ID); !f.Trashed || !bytes.Equal(f.Content, content) {
			t.Fatalf("Drive holds the file trashed=%v", f.Trashed)
		}
		if names := s.names(""); len(names) != 0 {
			t.Fatalf("the removed file is back: %q", names)
		}
		if ops, err := s.Rows().Ops(it.Ino); err != nil || len(ops) != 0 {
			t.Fatalf("the trashed file is left with the operations %+v, %v", ops, err)
		}
	})
}

func TestTrashingAFileNotTakenUpGoesToDrive(t *testing.T) {
	t.Parallel()
	onStand(t, func(t *testing.T, s *stand) {
		id := s.fromDrive("f.bin", []byte("in Drive"))
		s.start()
		w := s.writer(s.item("f.bin"))
		w.write(0, []byte("edited"))
		w.close()
		s.recover = func(step string) error {
			if step == localedits.StepSize {
				return syscall.EMFILE
			}
			return nil
		}
		s.restart()
		s.remove("f.bin")
		s.uploadAll()
		if f, _ := s.emu.Get(id); !f.Trashed || string(f.Content) != "in Drive" {
			t.Fatalf("the file in Drive: trashed %v, content %q", f.Trashed, f.Content)
		}
	})
}
