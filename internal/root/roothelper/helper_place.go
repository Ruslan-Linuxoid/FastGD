package roothelper

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

func (h *helper) openPlace(target string, over bool) (*os.File, error) {
	name := filepath.Base(target)
	if !filepath.IsAbs(target) || target != filepath.Clean(target) || name == "/" || name == "." || name == ".." {
		return nil, fmt.Errorf("%s: %w: not a clean absolute path", target, folderlist.ErrPlaceTaken)
	}
	above, err := h.openAbove(target)
	if err != nil {
		return nil, err
	}
	defer above.Close()
	place, err := openOrMake(above, name, target)
	if err != nil {
		return nil, err
	}
	if err := h.at(stepBeforeCheck); err != nil {
		place.Close()
		return nil, err
	}
	if err := h.checkFree(above, place, target, over); err != nil {
		place.Close()
		return nil, err
	}
	return place, nil
}

func statxPlace(fd int, st *unix.Statx_t) error {
	return unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_MNT_ID|unix.STATX_NLINK, st)
}

const placeMode = 0o755

func openOrMake(above *os.File, name, target string) (*os.File, error) {
	const flags = unix.O_PATH | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
	fd, err := unix.Openat(int(above.Fd()), name, flags, 0)
	if errors.Is(err, unix.ENOENT) {
		if unix.Mkdirat(int(above.Fd()), name, placeMode) != nil {
			return nil, fmt.Errorf("%s: %w: cannot make it", target, folderlist.ErrPlaceTaken)
		}
		fd, err = unix.Openat(int(above.Fd()), name, flags, 0)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w: not a folder", target, folderlist.ErrPlaceTaken)
	}
	return os.NewFile(uintptr(fd), target), nil
}

func (h *helper) openAbove(target string) (*os.File, error) {
	top, err := h.mountDev()
	if err != nil {
		return nil, err
	}
	resolved := filepath.Dir(target)
	fd, err := unix.Openat2(unix.AT_FDCWD, resolved, &unix.OpenHow{
		Flags: unix.O_PATH | unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: fromRoot})
	if err != nil {
		return nil, fmt.Errorf("%s: %w: the folder it would be made in is not there, or a link is on the way to it: %w",
			target, folderlist.ErrPlaceTaken, err)
	}
	above := os.NewFile(uintptr(fd), resolved)
	var st unix.Stat_t
	_, inMount := h.mountOf(resolved)
	if inMount == nil || folderlist.Within(resolved, h.mountPoint) || unix.Fstat(fd, &st) != nil || st.Dev == top {
		above.Close()
		return nil, fmt.Errorf("%s: %w: it is inside the mount of the daemon", target, folderlist.ErrPlaceTaken)
	}
	return above, nil
}

func (h *helper) unbind(target string) error {
	above, err := openAboveAsIs(target)
	if err != nil {
		return err
	}
	defer above.Close()
	name := filepath.Base(target)
	if h.isMountFolder(target) || !h.isOurs(target) {
		return fmt.Errorf("nothing of the daemon is mounted at %s", target)
	}
	top, err := h.mountDev()
	var st unix.Stat_t
	ownMount := err == nil && unix.Fstatat(int(above.Fd()), name, &st, unix.AT_SYMLINK_NOFOLLOW) == nil &&
		st.Dev == top
	if h.approvedFor(target, opBind) != nil && !ownMount {
		return fmt.Errorf("%s is neither a place approved for a stream nor a folder of the mount at %s", target,
			h.mountPoint)
	}
	return h.sys.unmount(filepath.Join(fdPath(above), name))
}

func openAboveAsIs(target string) (*os.File, error) {
	name := filepath.Base(target)
	if !filepath.IsAbs(target) || target != filepath.Clean(target) || name == "/" {
		return nil, fmt.Errorf("%s: not a clean absolute path", target)
	}
	dir := filepath.Dir(target)
	fd, err := unix.Openat2(unix.AT_FDCWD, dir, &unix.OpenHow{
		Flags: unix.O_PATH | unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: fromRoot})
	if err != nil {
		return nil, fmt.Errorf("%s: the folder it is in is not there, or a link is on the way to it: %w", target, err)
	}
	above := os.NewFile(uintptr(fd), dir)
	if at, err := os.Readlink(fdPath(above)); err != nil || at != dir {
		above.Close()
		return nil, fmt.Errorf("%s: the folder it is in moved", target)
	}
	return above, nil
}

func (h *helper) checkFree(above, place *os.File, target string, over bool) error {
	var up, in unix.Statx_t
	if h.sys.statx(int(above.Fd()), &up) != nil || h.sys.statx(int(place.Fd()), &in) != nil {
		return fmt.Errorf("%s: %w: cannot be looked at", target, folderlist.ErrPlaceTaken)
	}
	if up.Mask&unix.STATX_MNT_ID == 0 || in.Mask&unix.STATX_MNT_ID == 0 {
		return fmt.Errorf("%s: %w: the kernel tells no mount of a folder; binding folders needs Linux 5.8 or later",
			target, folderlist.ErrPlaceTaken)
	}
	if in.Mnt_id != up.Mnt_id {
		return fmt.Errorf("%s: %w: something is mounted there", target, folderlist.ErrPlaceTaken)
	}
	if in.Nlink == 0 {
		return fmt.Errorf("%s: %w: the folder is removed", target, folderlist.ErrPlaceTaken)
	}
	fd, err := unix.Openat(int(place.Fd()), ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	if over {
		defer closeFD(fd)
		return h.ownerFolder(fd, target)
	}
	dir := os.NewFile(uintptr(fd), target)
	defer dir.Close()
	if _, err := dir.Readdirnames(1); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%s: %w: the folder is not empty", target, folderlist.ErrPlaceTaken)
	}
	return nil
}

func (h *helper) ownerFolder(fd int, target string) error {
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil || h.owner <= 0 || int(st.Uid) != h.owner {
		return fmt.Errorf("%s: %w: a binding over files is of a folder of the owner of the mount", target,
			folderlist.ErrPlaceTaken)
	}
	return nil
}
