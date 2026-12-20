package reseal

import (
	"crypto/rand"
	"encoding/hex"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"strconv"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

const (
	machineBytes = 16
)

func MarkGen(store *database.Store) (string, error) {
	gen, _, err := store.GetState(statekeys.SealMarkGen)
	return gen, err
}

func CountMark(store *database.Store) error {
	gen, err := MarkGen(store)
	if err != nil {
		return err
	}
	n, _ := strconv.Atoi(gen)
	return store.SetState(statekeys.SealMarkGen, strconv.Itoa(n+1))
}

func KeepMachine(store *database.Store) (string, error) {
	if id, _, err := store.GetState(statekeys.Machine); err != nil || id != "" {
		return id, err
	}
	b := make([]byte, machineBytes)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	return id, store.SetState(statekeys.Machine, id)
}

func machine(store *database.Store) (string, error) {
	id, _, err := store.GetState(statekeys.Machine)
	return id, err
}
