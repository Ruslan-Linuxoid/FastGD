package roothelper

import (
	"errors"
	"fmt"
	"os"
	"path"

	"golang.org/x/sys/unix"
)

func (r copyRoot) remove(rel string, dir bool, left *LocalEntry, sum string) error {
	above, err := r.folderOf(rel)
	if err != nil {
		return err
	}
	defer closeFD(above)
	name := path.Base(rel)
	if left != nil && !dir {
		return r.removeSame(above, name, rel, *left, sum)
	}
	return r.removeItem(above, name, rel, dir)
}

func (r copyRoot) removeItem(above int, name, rel string, dir bool) error {
	var st unix.Stat_t
	if err := unix.Fstatat(above, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if errors.Is(err, unix.ENOENT) {
			return nil
		}
		return fmt.Errorf("%s: %s: %w", r.name, rel, err)
	}
	kind, flags := uint32(unix.S_IFREG), 0
	if dir {
		kind, flags = unix.S_IFDIR, unix.AT_REMOVEDIR
	}
	if st.Mode&unix.S_IFMT != kind || int(st.Uid) != r.uid {
		return fmt.Errorf("%s: %s is not of the owner of the mount, or not what Drive deleted", r.name, rel)
	}
	if err := unix.Unlinkat(above, name, flags); err != nil && !errors.Is(err, unix.ENOENT) {
		err = fmt.Errorf("%s: delete %s: %w", r.name, rel, err)
		if errors.Is(err, unix.ENOTEMPTY) {
			return full{err}
		}
		return err
	}
	return nil
}

func (r copyRoot) folderOf(rel string) (int, error) {
	var above int
	var err error
	if parent := path.Dir(rel); parent == "." {
		above, err = unix.Dup(r.fd)
	} else {
		above, err = at(r.fd, parent, unix.O_RDONLY|unix.O_DIRECTORY)
	}
	if err != nil {
		return -1, fmt.Errorf("%s: the folder of %s: %w", r.name, rel, err)
	}
	return above, nil
}

func (r copyRoot) removeSame(above int, name, rel string, left LocalEntry, sum string) error {
	fd, err := at(above, name, unix.O_PATH)
	if errors.Is(err, unix.ENOENT) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s: %s: %w", r.name, rel, err)
	}
	defer closeFD(fd)
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || int(st.Uid) != r.uid {
		return fmt.Errorf("%s: %s is not of the owner of the mount, or not what Drive deleted", r.name, rel)
	}
	if err := r.takeAway(above, name, st, left, sum); err != nil {
		return fmt.Errorf("%s: delete %s: %w", r.name, rel, err)
	}
	return nil
}

func (r copyRoot) takeAway(above int, name string, st unix.Stat_t, left LocalEntry, sum string) error {
	if !sameFile(st, left) || st.Ctim.Nano() != left.Ctime {
		return ErrNotSame
	}
	if err := r.h.at(stepBeforeGone + name); err != nil {
		return err
	}
	gone := goneName(st.Ino)
	if err := unix.Renameat2(above, name, above, gone, unix.RENAME_NOREPLACE); err != nil {
		return err
	}
	err := unix.Fstatat(above, gone, &st, unix.AT_SYMLINK_NOFOLLOW)
	if err == nil && sameFile(st, left) && (sum == "" || r.sameContent(above, gone, sum, nil)) {
		if err = unix.Unlinkat(above, gone, 0); err == nil {
			return nil
		}
	} else {
		err = errors.Join(ErrNotSame, err)
	}

	return errors.Join(err, unix.Renameat2(above, gone, above, name, unix.RENAME_NOREPLACE))
}

func sameFile(st unix.Stat_t, left LocalEntry) bool {
	return st.Ino == left.Ino && st.Size == left.Size && st.Mtim.Nano() == left.Mtime
}

func goneName(ino uint64) string {
	return fmt.Sprintf(".fastgd-gone-%d-%d", os.Getpid(), ino)
}
