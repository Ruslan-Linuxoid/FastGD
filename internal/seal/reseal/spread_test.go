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
	if err != nil || len(id) != 2*machineBytes || machine(store) != id {
		t.Fatalf("the id of the machine is %q, %q in the state, %v; want %d hex digits", id, machine(store), err,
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
	one := SendDelay(store, "f", 0)
	if one < 0 || one >= sendOver || SendDelay(store, "f", 0) != one || spread(id, "f", sendOver) != one {
		t.Fatalf("the spread of the file is %v, then %v; want one value under %v", one, SendDelay(store, "f", 0),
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
