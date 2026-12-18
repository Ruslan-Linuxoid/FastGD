package drivechanges_test

import (
	"fmt"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"slices"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func TestChangeDuringInitialLoadIsNotLost(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		first := s.emu.WriteFile(s.emu.Root(), "a-first.txt", nil)

		for i := range 1000 {
			s.emu.WriteFile(s.emu.Root(), fmt.Sprintf("f%04d", i), nil)
		}

		s.emu.API.OnListPage(func(n int) {
			if n == 1 {
				s.emu.Update(first, func(f *driveemulator.File) { f.Name = "renamed.txt" })
			}
		})
		s.start()
		names := s.names("")
		if !slices.Contains(names, "renamed.txt") || slices.Contains(names, "a-first.txt") {
			t.Fatalf("rename during the initial load is lost: %d names, renamed=%v first=%v",
				len(names), slices.Contains(names, "renamed.txt"), slices.Contains(names, "a-first.txt"))
		}
	})
}

func TestChangesAskForEveryDrive(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		s.emu.ResetRequests()
		s.poll()
		asked := false
		for _, r := range s.emu.Requests() {
			if r.Path != "/drive/v3/changes" {
				continue
			}
			asked = true
			if q := r.Query; q.Get("includeItemsFromAllDrives") != "true" || q.Get("supportsAllDrives") != "true" ||
				q.Get("restrictToMyDrive") == "true" {
				t.Fatalf("changes asked for not every drive: %v", q)
			}
		}
		if !asked {
			t.Fatal("the poll asked for no changes")
		}
	})
}

func (s *stand) changesPages() (n int) {
	for _, r := range s.emu.Requests() {
		if r.Path == "/drive/v3/changes" {
			n++
		}
	}
	return n
}

func TestChangesOfMoreThanOnePageAreAllApplied(t *testing.T) {

	onStand(t, func(t *testing.T, s *stand) {
		s.start()
		const files = 25
		for i := range files {
			s.emu.WriteFile(s.emu.Root(), fmt.Sprintf("f%04d", i), nil)
		}
		s.emu.ResetRequests()
		s.poll()
		if n := s.changesPages(); n < 2 {
			t.Fatalf("scenario not built: %d changes came in %d pages", files, n)
		}
		if got := len(s.names("")); got != files {
			t.Fatalf("after the poll the root lists %d files, want %d", got, files)
		}
		token, _, err := s.store.GetState(statekeys.ChangesToken)
		if err != nil || token == "" {
			t.Fatalf("the token after the pages is %q: %v", token, err)
		}
		s.emu.ResetRequests()
		s.poll()
		if n := s.changesPages(); n != 1 {
			t.Fatalf("the poll after the pages asked %d pages, want one that brings nothing", n)
		}
		if again, _, _ := s.store.GetState(statekeys.ChangesToken); again != token {
			t.Fatalf("a poll that brought nothing moved the token from %q to %q", token, again)
		}
		if got := len(s.names("")); got != files {
			t.Fatalf("after the second poll the root lists %d files", got)
		}
	}, driveemulator.WithPageMax(10))
}

func TestFileThatLeavesMyDriveLeavesTheMount(t *testing.T) {
	for name, how := range map[string]driveemulator.Parentless{
		"removed": driveemulator.ParentlessRemoved, "without parents": driveemulator.ParentlessShown,
	} {
		t.Run(name, func(t *testing.T) {
			onStand(t, func(t *testing.T, s *stand) {
				id := s.emu.WriteFile(s.emu.Root(), "f.bin", []byte("shared"))
				s.start()
				s.emu.TellParentless(how)
				s.emu.Update(id, func(f *driveemulator.File) { f.Parents = nil })
				s.poll()
				if _, err := s.at("f.bin"); err == nil {
					t.Fatal("a file that left My Drive is still in the mount")
				}
			})
		})
	}
}

func TestChangesNotifyTheKernel(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		dir := s.emu.Mkdir(s.emu.Root(), "dir")
		edited := s.emu.WriteFile(dir, "edited.txt", []byte("1"))
		renamed := s.emu.WriteFile(dir, "before.txt", []byte("2"))
		s.start()
		h := s.listen()
		dirIno := s.mustAt("dir").Ino
		editedIno, renamedIno := s.mustAt("dir/edited.txt").Ino, s.mustAt("dir/before.txt").Ino
		s.emu.Update(edited, func(f *driveemulator.File) { f.Content = []byte("11") })
		s.emu.Update(renamed, func(f *driveemulator.File) { f.Name = "after.txt" })
		s.poll()
		for _, name := range []string{"before.txt", "after.txt"} {
			if !h.entry(dirIno, name) {
				t.Errorf("no entry notification %d/%s in %q", dirIno, name, h.entries)
			}
		}

		if h.entry(dirIno, "edited.txt") {
			t.Errorf("the name of a file whose bytes changed is dropped: %q", h.entries)
		}
		if !h.of(editedIno, true) || !h.of(renamedIno, false) {
			t.Errorf("the kernel heard of the inodes %q", h.inodes)
		}
	})
}

func TestMoveTrashAndRemovalInDriveNotifyTheKernel(t *testing.T) {
	onStand(t, func(t *testing.T, s *stand) {
		from := s.emu.Mkdir(s.emu.Root(), "from")
		to := s.emu.Mkdir(s.emu.Root(), "to")
		moved := s.emu.WriteFile(from, "moved.txt", []byte("1"))
		trashed := s.emu.WriteFile(from, "trashed.txt", []byte("2"))
		removed := s.emu.WriteFile(from, "removed.txt", []byte("3"))
		s.start()
		fromIno, toIno := s.mustAt("from").Ino, s.mustAt("to").Ino
		removedIno := s.mustAt("from/removed.txt").Ino
		h := s.listen()
		s.emu.Update(moved, func(f *driveemulator.File) { f.Parents = []string{to} })
		s.emu.Update(trashed, func(f *driveemulator.File) { f.Trashed = true })
		s.emu.Delete(removed)
		s.poll()
		for _, name := range []string{"moved.txt", "trashed.txt", "removed.txt"} {
			if !h.entry(fromIno, name) {
				t.Fatalf("the kernel did not hear of %s in the folder it left: %q", name, h.entries)
			}
		}
		if !h.entry(toIno, "moved.txt") {
			t.Fatalf("the kernel did not hear of the name in the folder the file moved to: %q", h.entries)
		}
		if !h.of(removedIno, true) {
			t.Fatalf("the kernel is not told to drop the pages of the removed file: told %q", h.inodes)
		}
		if got := s.names("from"); len(got) != 0 {
			t.Fatalf("the folder the three left lists %q", got)
		}
		if got := s.names("to"); !slices.Equal(got, []string{"moved.txt"}) {
			t.Fatalf("the folder the file moved to lists %q", got)
		}
	})
}
