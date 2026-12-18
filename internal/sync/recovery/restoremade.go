package recovery

import (
	"errors"
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

var errNoFileID = errors.New("the copy names a file by an id that is neither a fileId nor a key made here")

func forGood(err error) bool {
	return errors.Is(err, errNoFileID) || errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENAMETOOLONG)
}

func finish(store *database.Store) error { return store.DeleteState(statekeys.RestoreFrom) }

func (rs restorer) settle(r Restorer, old *database.ReadOnly, from string, it stored.Item) (bool, error) {
	done, err := rs.file(r, old, from, it)
	if err == nil || forGood(err) {
		err = errors.Join(err, rs.store.DeleteState(statekeys.RestoreMade.Of(it.ID)))
	}
	return done, err
}

func (rs restorer) make(r Restorer, f restoring, dir stored.Item) (bool, error) {
	if err := rs.store.SetState(statekeys.RestoreMade.Of(f.it.ID), madeAt(dir, f.it.Name)); err != nil {
		return false, err
	}
	made, err := r.Create(dir, f.it.Name, drivekinds.KindFile)
	if err != nil {
		return false, err
	}
	return true, rs.take(r, f, made, false)
}

func madeAt(dir stored.Item, name string) string { return dir.ID + "/" + name }

func (rs restorer) madeHere(f restoring, dir, target stored.Item) bool {
	at, ok, err := rs.store.GetState(statekeys.RestoreMade.Of(f.it.ID))
	return err == nil && ok && at == madeAt(dir, target.Name) && target.Kind == drivekinds.KindFile
}
