package roothelper

import (
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
)

type kernel interface {
	typesAt(dir string) ([]string, error)

	mount(source, target string) error

	unmount(target string) error

	statx(fd int, st *unix.Statx_t) error
}

type linux struct{}

func (linux) typesAt(dir string) ([]string, error) { return mounttable.At(dir) }

func (linux) mount(source, target string) error {
	return syscall.Mount(source, target, "", syscall.MS_BIND, "")
}

func (linux) unmount(target string) error {
	return syscall.Unmount(target, syscall.MNT_DETACH|unix.UMOUNT_NOFOLLOW)
}

func (linux) statx(fd int, st *unix.Statx_t) error { return statxPlace(fd, st) }

const (
	stepBeforeOpen  = "before open"
	stepBeforeCheck = "before check"
	StepBeforeMount = "before mount"
	stepAfterMake   = "after make "
	stepAfterChmod  = "after chmod "
	stepAfterRename = "after rename "
	stepBeforeGone  = "before gone "
	stepBeforeWatch = "before watch"
)

func (h *helper) at(step string) error {
	if h == nil || h.fault == nil {
		return nil
	}
	return h.fault(step)
}
