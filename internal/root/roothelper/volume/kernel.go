package volume

import (
	"errors"
	"os"
	"strconv"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
)

type kernel interface {
	typesAt(dir string) ([]string, error)

	openFUSE() (*os.File, error)

	mountFUSE(target string, fd uintptr, ro bool, uid, gid int) error

	unmountFUSE(target string) (detached bool, err error)

	probe(dir string) error

	mkdirAt(at int, name string, mode uint32) error

	fstat(fd int, st *unix.Stat_t) error
}

type linux struct{}

func (linux) typesAt(dir string) ([]string, error) { return mounttable.At(dir) }

func (linux) openFUSE() (*os.File, error) { return os.OpenFile("/dev/fuse", os.O_RDWR, 0) }

func (linux) mountFUSE(target string, fd uintptr, ro bool, uid, gid int) error {
	flags := uintptr(unix.MS_NOSUID | unix.MS_NODEV)
	if ro {
		flags |= unix.MS_RDONLY
	}
	return unix.Mount(mounttable.MountSource, target, mounttable.MountType, flags, options(fd, uid, gid))
}

func options(fd uintptr, uid, gid int) string {
	return "fd=" + strconv.FormatUint(uint64(fd), 10) + ",rootmode=40000,user_id=" + strconv.Itoa(uid) +
		",group_id=" + strconv.Itoa(gid) + ",allow_other,default_permissions"
}

func (linux) unmountFUSE(target string) (bool, error) {
	err := unix.Unmount(target, unix.UMOUNT_NOFOLLOW)
	if !errors.Is(err, unix.EBUSY) {
		return false, err
	}
	return true, unix.Unmount(target, unix.MNT_DETACH|unix.UMOUNT_NOFOLLOW)
}

func (linux) probe(dir string) error {
	_, err := os.ReadDir(dir)
	return err
}

func (linux) mkdirAt(at int, name string, mode uint32) error { return unix.Mkdirat(at, name, mode) }

func (linux) fstat(fd int, st *unix.Stat_t) error { return unix.Fstat(fd, st) }
