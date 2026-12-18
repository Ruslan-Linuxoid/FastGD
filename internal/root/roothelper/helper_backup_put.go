package roothelper

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

func (r copyRoot) put(h *helper, req copyRequest) (to, sum string, err error) {
	dest, err := cleanRel(req.Dest)
	if err != nil {
		return "", "", err
	}
	folder, err := h.openMountFolder(req.Source)
	if err != nil {
		return "", "", err
	}
	defer closeFD(folder)
	if req.Dir {
		return dest, "", r.putDir(folder, dest)
	}
	dir, name := path.Split(dest)
	dfd, err := r.mountDirs(folder, path.Clean(dir))
	if err != nil {
		return "", "", err
	}
	defer closeFD(dfd)
	src, err := r.openOwnFile(r.fd, req.Rel)
	if err != nil {
		return "", "", err
	}
	defer src.Close()
	if !req.Replace {
		if name, err = freeIn(dfd, name); err != nil {
			return "", "", err
		}
	}
	sum, err = r.writeToMount(dfd, name, src, req.Replace)
	if err != nil && !req.Replace {
		_ = unix.Unlinkat(dfd, name, 0)
	}
	return path.Join(dir, name), sum, err
}

func (r copyRoot) putDir(folder int, dest string) error {
	fd, err := r.mountDirs(folder, dest)
	if err == nil {
		closeFD(fd)
	}
	return err
}

func (h *helper) openMountFolder(source string) (int, error) {
	top, err := h.mountDev()
	if err != nil {
		return -1, err
	}
	resolved, err := filepath.EvalSymlinks(source)
	if err != nil {
		return -1, err
	}
	if !folderlist.Within(resolved, h.mountPoint) {
		return -1, fmt.Errorf("%s is not inside the mount of the daemon at %s", source, h.mountPoint)
	}
	fd, err := unix.Open(resolved, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, fmt.Errorf("%s: %w", source, err)
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil || st.Dev != top {
		closeFD(fd)
		return -1, fmt.Errorf("%s is not a folder of the mount of the daemon", source)
	}
	return fd, nil
}

func (r copyRoot) mountDirs(folder int, rel string) (int, error) {
	cur, err := unix.Dup(folder)
	if err != nil || rel == "." {
		return cur, err
	}
	for name := range strings.SplitSeq(rel, "/") {
		next, err := at(cur, name, unix.O_RDONLY|unix.O_DIRECTORY)
		if errors.Is(err, unix.ENOENT) {
			if err = unix.Mkdirat(cur, name, r.dirMode); err == nil || errors.Is(err, unix.EEXIST) {
				next, err = at(cur, name, unix.O_RDONLY|unix.O_DIRECTORY)
			}
		}
		closeFD(cur)
		if err != nil {
			return -1, fmt.Errorf("the folder %s in the mount: %w", rel, err)
		}
		cur = next
	}
	return cur, nil
}

func freeIn(dfd int, name string) (string, error) {
	free := name
	for n := 1; ; n++ {
		var st unix.Stat_t
		err := unix.Fstatat(dfd, free, &st, unix.AT_SYMLINK_NOFOLLOW)
		if errors.Is(err, unix.ENOENT) {
			return free, nil
		}
		if err != nil {
			return "", err
		}
		free = numberedName(name, n)
	}
}

func (r copyRoot) writeToMount(dfd int, name string, src *os.File, replace bool) (string, error) {
	var st unix.Stat_t
	if err := unix.Fstat(int(src.Fd()), &st); err != nil {
		return "", err
	}
	flags := unix.O_WRONLY | unix.O_CREAT | unix.O_TRUNC | unix.O_NOFOLLOW | unix.O_CLOEXEC
	if !replace {
		flags |= unix.O_EXCL
	}
	fd, err := unix.Openat(dfd, name, flags, r.fileMode)
	if err != nil {
		return "", fmt.Errorf("%s in the mount: %w", name, err)
	}
	dst := os.NewFile(uintptr(fd), name)
	read := md5.New()
	to := io.MultiWriter(diskio.Writer(dst, diskio.Background), read)
	if _, err := io.Copy(to, pulsing{src, pulseOf(r)}); err != nil {
		dst.Close()
		return "", err
	}

	mtime := st.Mtim
	_ = setTimesFD(fd, mtime)
	if err := diskio.Sync(dst, diskio.Background); err != nil {
		dst.Close()
		return "", err
	}
	return hex.EncodeToString(read.Sum(nil)), dst.Close()
}
