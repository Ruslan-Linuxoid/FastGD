package saveover

import (
	"fmt"
	"strconv"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/lostfound"
)

func Replace(v database.Visible, it stored.Item, target stored.Ino, into filetree.Folder, name string,
	service *bool,
) error {
	return filetree.Change(v, "replace for a swap", func(o filetree.Ops) error {
		parent, err := into(o)
		if err != nil {
			return err
		}
		if err := o.Replace(it, target, parent, name, service); err != nil {
			return err
		}
		if err := lostfound.LeaveLost(o, it, parent); err != nil {
			return err
		}
		return waitSwap(o.Tx(), it.Ino, target)
	})
}

func waitSwap(tx database.Tx, src, target stored.Ino) error {
	return tx.SetState(swapKey(src), inoText(target))
}

func ReplaceSaved(v database.Visible, it stored.Item, saved, target stored.Ino, into filetree.Folder, name string,
	service *bool,
) error {
	return filetree.Change(v, "replace a file a swap waits for", func(o filetree.Ops) error {
		parent, err := into(o)
		if err != nil {
			return err
		}
		if err := o.Replace(it, saved, parent, name, service); err != nil {
			return err
		}
		if err := lostfound.LeaveLost(o, it, parent); err != nil {
			return err
		}
		if err := endSwapWait(o.Tx(), saved); err != nil {
			return err
		}
		return waitSwap(o.Tx(), it.Ino, target)
	})
}

func Target(q database.DB, src stored.Ino) (stored.Ino, bool, error) {
	target, err := statekeys.Value(q, swapKey(src))
	if err != nil {
		return 0, false, fmt.Errorf("a swap that waits: %w", err)
	}
	if target == "" {
		return 0, false, nil
	}
	n, err := strconv.ParseUint(target, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("a swap that waits, %s: %s", swapKey(src), target)
	}
	return stored.Ino(n), true, nil
}

func Waited(v database.Visible, it, target stored.Item) error {
	return filetree.Change(v, "swap "+it.ID+" into "+target.ID+" waited for", func(o filetree.Ops) error {
		if err := o.Swap(it, target, it.Parent, it.Name); err != nil {
			return err
		}
		return endSwapWait(o.Tx(), it.Ino)
	})
}

func Drop(v database.Visible, src stored.Ino) error {
	return filetree.Change(v, "give up a swap", func(o filetree.Ops) error {
		return endSwapWait(o.Tx(), src)
	})
}

func Waits(q database.DB) (map[stored.Ino]stored.Ino, error) {
	waits, err := statekeys.Under(q, statekeys.SwapWait)
	if err != nil {
		return nil, fmt.Errorf("the swaps that wait: %w", err)
	}
	out := map[stored.Ino]stored.Ino{}
	for key, value := range waits {
		src, err1 := strconv.ParseUint(key, 10, 64)
		target, err2 := strconv.ParseUint(value, 10, 64)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("a swap that waits, %s: %s", key, value)
		}
		out[stored.Ino(src)] = stored.Ino(target)
	}
	return out, nil
}

func Holds(q database.DB, ino stored.Ino) (bool, error) {
	waits, err := Waits(q)
	if err != nil {
		return false, err
	}
	for src, target := range waits {
		if src == ino || target == ino {
			return true, nil
		}
	}
	return false, nil
}

func Waiting(q database.DB) ([]stored.Ino, error) {
	waits, err := Waits(q)
	if err != nil {
		return nil, err
	}
	var out []stored.Ino
	for src, target := range waits {
		out = append(out, src, target)
	}
	return out, nil
}

func endSwapWait(tx database.Tx, src stored.Ino) error {
	return tx.DeleteState(swapKey(src))
}

func swapKey(src stored.Ino) statekeys.Key { return statekeys.SwapWait.Of(inoText(src)) }

func inoText(ino stored.Ino) string { return strconv.FormatUint(uint64(ino), 10) }
