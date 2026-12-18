package roothelper

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/watch"
)

const fromRoot = unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_MAGICLINKS

func (h *helper) openCopyRoot(target string) (copyRoot, error) {
	r, above, err := h.openCopyPlace(target)
	if err != nil {
		return copyRoot{}, err
	}
	defer closeFD(above)
	name := filepath.Base(target)
	fd, err := openRootDir(above, name)
	if errors.Is(err, unix.ENOENT) {
		if err := r.ownDirFD(above); err != nil {
			return copyRoot{}, fmt.Errorf("%s: %w: the folder it would be made in is not of the owner of the mount, "+
				"uid %d", target, folderlist.ErrPlaceTaken, h.owner)
		}
		fd, err = r.makeOwned(above, name, openRootDir)
	}
	if err != nil {
		return copyRoot{}, fmt.Errorf("%s: %w", target, placeErr(err))
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil || int(st.Uid) != r.uid || h.isOurs(target) {
		closeFD(fd)
		return copyRoot{}, fmt.Errorf("%s: %w: a copy goes into a folder of the owner of the mount, uid %d",
			target, folderlist.ErrPlaceTaken, h.owner)
	}
	r.fd, r.gid = fd, int(st.Gid)
	return r, nil
}

func (h *helper) openCopyPlace(target string) (copyRoot, int, error) {
	r := copyRoot{uid: h.owner, gid: h.ownerGroup, fileMode: h.fileMode, dirMode: h.dirMode, name: target,
		h: h}
	name := filepath.Base(target)
	if !filepath.IsAbs(target) || target != filepath.Clean(target) || name == "/" {
		return r, -1, fmt.Errorf("%s: %w: not a clean absolute path", target, folderlist.ErrPlaceTaken)
	}
	top, err := h.mountDev()
	if err != nil {
		return r, -1, err
	}
	dir := filepath.Dir(target)
	above, err := unix.Openat2(unix.AT_FDCWD, dir, &unix.OpenHow{
		Flags: unix.O_PATH | unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: fromRoot})
	if err != nil {
		return r, -1, fmt.Errorf("%s: the folder it lies in: %w", target, placeErr(err))
	}
	var st unix.Stat_t
	_, inMountIn := h.mountOf(dir)
	if inMountIn == nil || folderlist.Within(dir, h.mountPoint) || unix.Fstat(above, &st) != nil || st.Dev == top {
		closeFD(above)
		return r, -1, fmt.Errorf("%s: %w: it is inside the mount of the daemon", target, folderlist.ErrPlaceTaken)
	}
	return r, above, nil
}

func openRootDir(above int, name string) (int, error) {
	return unix.Openat(above, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
}

func placeErr(err error) error {
	if errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.ELOOP) {
		return fmt.Errorf("%w: not a folder, or a link is on the way to it: %w", folderlist.ErrPlaceTaken, err)
	}
	return err
}

func (r copyRoot) ownDirFD(fd int) error { return watch.OwnDir(fd, r.uid) }

func (r copyRoot) openOwnFile(dir int, rel string) (*os.File, error) {
	p, err := at(dir, rel, unix.O_PATH)
	if err != nil {
		return nil, err
	}
	defer closeFD(p)
	if err := r.ownFile(p); err != nil {
		return nil, fmt.Errorf("%s: %s: %w", r.name, rel, err)
	}
	fd, err := unix.Open("/proc/self/fd/"+strconv.Itoa(p), unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), rel), nil
}

func (h *helper) checkPlace(target, source string) (int64, string, error) {
	if h.owner <= 0 {
		return 0, "", errors.New("the helper copies for no owner: the config names a user other than root")
	}
	mp, err := h.mountOf(source)
	if err != nil {
		return 0, "", err
	}
	h.mountPoint = mp
	if !filepath.IsAbs(target) {
		return 0, "", fmt.Errorf("%s: %w: not an absolute path", target, folderlist.ErrPlaceTaken)
	}
	if dir, err := filepath.EvalSymlinks(filepath.Dir(filepath.Clean(target))); err == nil {
		target = filepath.Join(dir, filepath.Base(target))
	}
	if err := h.approvedFor(target, copyCheck); err != nil {
		return 0, "", err
	}
	free, err := h.roomAt(target)
	return free, target, err
}

func (h *helper) answerCheck(req copyRequest) (reply, error) {
	free, placed, err := h.checkPlace(req.Root, req.Source)
	if err != nil {
		h.log.Warn("no copy may go to "+req.Root, "err", err)
		return reply{}, fmt.Errorf("%s: %w: no copy may go there; the log of the service tells why", req.Root,
			folderlist.ErrPlaceTaken)
	}
	return reply{Free: free, Path: placed}, nil
}

func (h *helper) roomAt(target string) (int64, error) {
	r, above, err := h.openCopyPlace(target)
	if err != nil {
		return 0, err
	}
	defer closeFD(above)
	at := above
	fd, err := openRootDir(above, filepath.Base(target))
	switch {
	case errors.Is(err, unix.ENOENT):
		err = r.ownDirFD(above)
	case err == nil:
		defer closeFD(fd)
		at, err = fd, r.ownDirFD(fd)
	}
	if err != nil || h.isOurs(target) {
		return 0, fmt.Errorf("%s: %w: a copy goes into a folder of the owner of the mount, uid %d, or is made in one",
			target, folderlist.ErrPlaceTaken, h.owner)
	}
	var st unix.Statfs_t
	if err := unix.Fstatfs(at, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * st.Bsize, nil
}
