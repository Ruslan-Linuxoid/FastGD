package reseal

import (
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func storeOver(t *testing.T) *database.Store {
	t.Helper()
	store, err := database.Open(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestTheIDOfTheMachineIsMadeOnce(t *testing.T) {
	t.Parallel()
	store := storeOver(t)
	id, err := KeepMachine(store)
	kept, kerr := machine(store)
	if err != nil || kerr != nil || len(id) != 2*machineBytes || kept != id {
		t.Fatalf("the id of the machine is %q, %q in the state, %v, %v; want %d hex digits", id, kept, err, kerr,
			2*machineBytes)
	}
	if again, err := KeepMachine(store); err != nil || again != id {
		t.Fatalf("the id of the machine changed from %q to %q, %v", id, again, err)
	}
}

func TestTheSpreadIsOfTheMachineAndTheFile(t *testing.T) {
	t.Parallel()
	store := storeOver(t)
	id, err := KeepMachine(store)
	if err != nil {
		t.Fatal(err)
	}
	one, err := SendDelay(store, "f", 0)
	again, aerr := SendDelay(store, "f", 0)
	if err != nil || aerr != nil || one < 0 || one >= sendOver || again != one || spread(id, "f", sendOver) != one {
		t.Fatalf("the spread of the file is %v, then %v, %v, %v; want one value under %v", one, again, err, aerr,
			sendOver)
	}
	if spread(id+"0", "f", sendOver) == one {
		t.Fatal("two machines put off the file for as long")
	}
}

func TestTheSpreadIsFNVOfTheMachineAndTheFile(t *testing.T) {
	t.Parallel()
	if got := spread("machine", "file", sendOver); got != 3767282540 {
		t.Fatalf("the spread of the pair is %v; want 3.76728254s", got)
	}
}

func TestTheSpreadFailsWithoutTheIDOfTheMachine(t *testing.T) {
	t.Parallel()
	store := storeOver(t)
	if _, err := KeepMachine(store); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if d, err := SendDelay(store, "f", 0); err == nil {
		t.Fatalf("the spread over a closed database is %v, want an error", d)
	}
}
