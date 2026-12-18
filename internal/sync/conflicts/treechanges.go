package conflicts

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

func Rename(v database.Visible, it stored.Item, into filetree.Folder, name string, service *bool) error {
	return filetree.Change(v, "rename", func(o filetree.Ops) error {
		parent, err := into(o)
		if err != nil {
			return err
		}
		if err := o.Rename(it, parent, name, service); err != nil {
			return err
		}
		return lostfound.LeaveLost(o, it, parent)
	})
}

func Replace(v database.Visible, it stored.Item, target stored.Ino, into filetree.Folder, name string,
	service *bool,
) error {
	return filetree.Change(v, "replace", func(o filetree.Ops) error {
		parent, err := into(o)
		if err != nil {
			return err
		}
		if err := o.Replace(it, target, parent, name, service); err != nil {
			return err
		}
		return lostfound.LeaveLost(o, it, parent)
	})
}

func Swap(v database.Visible, it, target stored.Item, into filetree.Folder, name string) error {
	return filetree.Change(v, "swap "+it.ID+" into "+target.ID, func(o filetree.Ops) error {
		parent, err := into(o)
		if err != nil {
			return err
		}
		if err := o.Swap(it, target, parent, name); err != nil || !it.Lost {
			return err
		}
		return lostfound.Prune(o, it.Parent)
	})
}

func forget(o filetree.Ops, ino stored.Ino) (bool, error) {
	parent, gone, err := o.Forget(ino)
	if err != nil || !gone {
		return false, err
	}
	if err := lostfound.ForgetNotes(o, ino); err != nil {
		return false, err
	}
	return true, lostfound.Prune(o, parent)
}

func remoteState(v database.Visible, ino stored.Ino, remote *stored.Item) error {
	return filetree.Change(v, "take Drive's state", func(o filetree.Ops) error {
		tx := o.Tx()

		if _, err := tx.Exec(`DELETE FROM pieces WHERE ino = ?`, ino); err != nil {
			return err
		}
		if remote == nil {
			_, err := tx.Exec(`DELETE FROM items WHERE ino = ?`, ino)
			return err
		}
		if err := tx.TakeDrivesState(ino); err != nil {
			return err
		}
		return tx.Upsert(*remote)
	})
}

func remoteName(v database.Visible, it stored.Item, name, parent string) error {
	return filetree.Change(v, "take Drive's name", func(o filetree.Ops) error {
		return o.Tx().TakeDrivesName(it, name, parent)
	})
}
