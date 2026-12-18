package rootfiles

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/durable"
)

func readList[T any](path string, owner int) ([]T, error) {
	if err := ownedBy(filepath.Dir(path), owner, true); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.ENOENT) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	if err := ownedFD(f, owner, false); err != nil {
		return nil, err
	}
	var list []T
	if err := json.NewDecoder(f).Decode(&list); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return list, nil
}

func ownedBy(path string, owner int, dir bool) error {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	return ownedFD(f, owner, dir)
}

func ownedFD(f *os.File, owner int, dir bool) error {
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || fi.IsDir() != dir || (!dir && !fi.Mode().IsRegular()) || int(st.Uid) != owner ||
		fi.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("%s is not of uid %d alone: the list of the places is root's", f.Name(), owner)
	}
	return nil
}

func changeList[T any](path string, change func([]T) []T) error {
	return holdList(path, func(list []T) error {
		data, err := json.MarshalIndent(change(list), "", "  ")
		if err != nil {
			return err
		}

		return durable.WriteFile(path, append(data, '\n'))
	})
}

func holdList[T any](path string, use func([]T) error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := ownedBy(dir, os.Geteuid(), true); err != nil {
		return err
	}
	lock, err := os.OpenFile(path+".lock", os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX); err != nil {
		return err
	}
	list, err := readList[T](path, os.Geteuid())
	if err != nil {
		return err
	}
	return use(list)
}
