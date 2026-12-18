package roothelper

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestADeletionOfAFullFolderIsRefusedAsNotEmpty(t *testing.T) {
	t.Parallel()
	s := newCopyStand(t)
	if err := os.MkdirAll(filepath.Join(s.place, "d"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.place, "d", "own.txt"), []byte("own"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := s.th.copyStep(copyRequest{Op: copyDel, Root: s.place, Rel: "d", Source: s.source, Dir: true})
	if codeOf(err) != CodeNotEmpty || !errors.Is(Refusal("words", codeOf(err)), ErrNotEmpty) {
		t.Fatalf("a deletion of a full folder gave %v", err)
	}
	if _, err := os.Stat(filepath.Join(s.place, "d", "own.txt")); err != nil {
		t.Fatalf("the folder lost its item: %v", err)
	}
}
