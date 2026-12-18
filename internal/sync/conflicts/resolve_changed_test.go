package conflicts

import (
	"context"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestARenameThatFailsLeavesTheNextToTakeDrivesName(t *testing.T) {
	s := settle(t, t.TempDir(), newDrive(), nil)
	theirs := s.fromDrive(t, nil, "a.txt", []byte("x"))
	theirs.Name = "theirs.txt"
	s.ResolveChanged(context.Background(), nil, []stored.Item{{ID: "gone", Name: "g.txt"}, theirs}, nil)
	if got := s.at(t, "theirs.txt"); got.ID != theirs.ID {
		t.Fatalf("Drive's name holds %q, want the renamed item", got.ID)
	}
	if !s.logs.tells("id=gone") {
		t.Error("the rename that failed is not logged")
	}
}

func TestAStrandedFileWithNoPathReadIsLogged(t *testing.T) {
	s := settle(t, t.TempDir(), newDrive(), nil)
	if err := s.store.Close(); err != nil {
		t.Fatal(err)
	}
	s.moveStranded(context.Background(), stored.Item{ID: "f", Ino: 99}, nil)
	if !s.logs.tells("id=f") {
		t.Error("a path that cannot be read is not logged")
	}
}
