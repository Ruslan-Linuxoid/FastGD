package rootfiles

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

type Place struct {
	Target string          `json:"target"`
	Mode   folderlist.Mode `json:"mode,omitempty"`
}

type Places struct {
	Path  string
	Owner int
}

func (p Places) Allows(target string, modes ...folderlist.Mode) error {
	list, err := readList[Place](p.Path, p.Owner)
	if err != nil {
		return fmt.Errorf("%s: %w: %w", target, folderlist.ErrNotApproved, err)
	}

	placed := folderlist.PlaceOf(target)
	if slices.ContainsFunc(list, func(pl Place) bool { return pl.Target == placed && slices.Contains(modes, pl.Mode) }) {
		return nil
	}
	return fmt.Errorf("%s: %w", target, folderlist.ErrNotApproved)
}

func ApprovePlace(path string, pl Place) (bool, error) {
	pl.Target = folderlist.PlaceOf(pl.Target)
	added := false
	err := changeList(path, func(list []Place) []Place {
		if slices.Contains(list, pl) {
			return list
		}
		added = true
		return append(list, pl)
	})
	return added, err
}

func WithdrawPlace(path, target string) error {
	target = folderlist.PlaceOf(target)
	return changeList(path, func(list []Place) []Place {
		return slices.DeleteFunc(list, func(pl Place) bool { return pl.Target == target })
	})
}

func UnapprovePlace(path string, pl Place) error {
	pl.Target = folderlist.PlaceOf(pl.Target)
	return changeList(path, func(list []Place) []Place {
		return slices.DeleteFunc(list, func(x Place) bool { return x == pl })
	})
}

func TellOldPlaces(path, mark string, load func() ([]folderlist.Row, error), log *slog.Logger) error {
	if first, err := takeMark(mark); err != nil || !first {
		return err
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	rows, err := load()
	if err != nil {
		log.Warn("the old list could not be read: approve the places with sudo fastgd mount add", "err", err)
		return nil
	}
	for _, r := range rows {
		if r.State != folderlist.Ignored {
			log.Warn("a place of the old list waits for root: approve it with sudo fastgd mount add",
				"at", folderlist.PlaceOf(r.Target), "mode", r.Mode.Name(), "folder", r.Folder)
		}
	}
	return nil
}

func takeMark(mark string) (bool, error) {
	if err := os.MkdirAll(filepath.Dir(mark), 0o700); err != nil {
		return false, err
	}
	if err := ownedBy(filepath.Dir(mark), os.Geteuid(), true); err != nil {
		return false, fmt.Errorf("the mark of the old list told: %w", err)
	}

	f, err := os.OpenFile(mark, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if errors.Is(err, os.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, errors.Join(diskio.Sync(f, diskio.Background), f.Close())
}
