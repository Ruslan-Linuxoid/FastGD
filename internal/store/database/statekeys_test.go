package database

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

func TestTheRootAndTheTokenWrittenBeforeRead(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	if _, err := s.w.Exec(`INSERT INTO state(key, value) VALUES ('root_id', 'r1'), ('changes_token', '42')`); err != nil {
		t.Fatal(err)
	}
	if root, err := statekeys.ReadRoot(s.Read()); err != nil || root != "r1" {
		t.Fatalf("the root reads %q, %v; want r1", root, err)
	}
	if token, ok, err := s.GetState(statekeys.ChangesToken); err != nil || !ok || token != "42" {
		t.Fatalf("the token reads %q, %v, %v; want 42", token, ok, err)
	}
}
