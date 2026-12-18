package database

import (
	"reflect"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestTheStatesOfOperationsKeepTheirNumbers(t *testing.T) {
	t.Parallel()
	got := []stored.OpState{stored.OpQueued, stored.OpSending, stored.OpFailed}
	if want := []stored.OpState{0, 1, 2}; !reflect.DeepEqual(got, want) {
		t.Errorf("the states: %v, want %v", got, want)
	}
}

func TestDeletingOperationsTakesTheirDependencies(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	for _, q := range []string{
		`INSERT INTO ops(id, ino, state) VALUES (1, 7, 0), (2, 8, 0), (3, 9, 0)`,
		`INSERT INTO op_deps(op, needs) VALUES (2, 1), (3, 2), (3, 1)`,
	} {
		if _, err := s.w.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	err := s.InTx("delete", func(tx Tx) error { return tx.DeleteOps(`ino = ? AND state = ?`, 8, stored.OpQueued) })
	if err != nil {
		t.Fatal(err)
	}
	var ops, deps string
	if err := s.r.QueryRow(`SELECT group_concat(id) FROM (SELECT id FROM ops ORDER BY id)`).Scan(&ops); err != nil {
		t.Fatal(err)
	}
	err = s.r.QueryRow(`SELECT group_concat(op || '>' || needs) FROM (SELECT op, needs FROM op_deps ORDER BY op, needs)`).
		Scan(&deps)
	if err != nil {
		t.Fatal(err)
	}
	if ops != "1,3" || deps != "3>1" {
		t.Errorf("left the operations %s and the dependencies %s, want 1,3 and 3>1", ops, deps)
	}
}

func TestAPrefixOfTheStateMatchesItsUnderscoreAlone(t *testing.T) {
	t.Parallel()
	s := openTest(t)
	if err := s.SetState(statekeys.KeptRevision.Of("a"), "r1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.w.Exec(`INSERT INTO state(key, value) VALUES ('keptXrevision:b', 'r2')`); err != nil {
		t.Fatal(err)
	}
	got, err := statekeys.Under(s.r, statekeys.KeptRevision)
	if want := map[string]string{"a": "r1"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("the kept revisions: %v, %v; want %v", got, err, want)
	}
}
