package volume

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
)

type Root struct {
	MountIn string

	Owner, Group int
	DirMode      uint32

	DaemonUID, DaemonGID int
	Log                  *slog.Logger

	sys kernel
}

var errNoName = errors.New("no name of a folder in mount_in")

func checkName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
		return fmt.Errorf("%q: %w", name, errNoName)
	}
	return nil
}

func (r *Root) kernel() kernel {
	if r.sys == nil {
		return linux{}
	}
	return r.sys
}

func closeFD(fd int) { _ = unix.Close(fd) }

func (r *Root) mount(name string, ro bool) (*os.File, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	in, err := r.openMountIn(true)
	if err != nil {
		return nil, err
	}
	defer closeFD(in)
	if err := r.clearDead(in, name); err != nil {
		return nil, err
	}
	if err := r.makeOwned(in, name); err != nil {
		return nil, err
	}
	dir, err := r.openOwned(in, name, unix.O_NOFOLLOW)
	if err != nil {
		return nil, err
	}
	defer closeFD(dir)
	dev, err := r.kernel().openFUSE()
	if err != nil {
		return nil, fmt.Errorf("open the device of FUSE: %w", err)
	}
	at := filepath.Join(r.MountIn, name)
	if err := r.kernel().mountFUSE("/proc/self/fd/"+strconv.Itoa(dir), dev.Fd(), ro, r.DaemonUID,
		r.DaemonGID); err != nil {
		dev.Close()
		return nil, fmt.Errorf("mount the volume at %s: %w", at, err)
	}
	return dev, nil
}

func (r *Root) makeOwned(at int, name string) error {
	err := r.kernel().mkdirAt(at, name, r.DirMode)
	if errors.Is(err, unix.EEXIST) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("make %s for the volume: %w", spelled(at, name), err)
	}
	fd, err := unix.Openat(at, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("open %s, made for the volume: %w", spelled(at, name), err)
	}
	defer closeFD(fd)

	var st unix.Stat_t
	if err := r.kernel().fstat(fd, &st); err != nil {
		return err
	}
	bare, err := empty(fd)
	if err != nil {
		return fmt.Errorf("read %s, made for the volume: %w", spelled(at, name), err)
	}
	if int(st.Uid) != os.Geteuid() || !bare {
		return fmt.Errorf("%s, made for the volume, was put in place of meanwhile: no folder is given to the owner",
			spelled(at, name))
	}
	err = unix.Fchown(fd, r.Owner, r.Group)
	if err == nil {

		err = unix.Fchmod(fd, r.DirMode)
	}
	if err != nil {
		return fmt.Errorf("give %s, made for the volume, to the owner: %w", spelled(at, name), err)
	}
	return nil
}

const direntsBuf = 4096

func empty(fd int) (bool, error) {
	buf := make([]byte, direntsBuf)
	for {
		n, err := unix.Getdents(fd, buf)
		if err != nil || n <= 0 {
			return err == nil, err
		}
		if _, count, _ := unix.ParseDirent(buf[:n], 1, nil); count > 0 {
			return false, nil
		}
	}
}

func (r *Root) openOwned(at int, name string, flags int) (int, error) {
	fd, err := unix.Openat(at, name, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC|flags, 0)
	if err != nil {
		return -1, fmt.Errorf("open %s for the volume: %w", spelled(at, name), err)
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		_ = unix.Close(fd)
		return -1, err
	}
	if int(st.Uid) != r.Owner {
		_ = unix.Close(fd)
		return -1, fmt.Errorf("%s is of the user %d, not of the owner of the mount %d: no volume goes there; "+
			"take uid and gid out of the config, or set mount_in, then run fastgd", spelled(at, name), st.Uid, r.Owner)
	}
	return fd, nil
}

func spelled(at int, name string) string {
	if at == unix.AT_FDCWD {
		return name
	}
	dir, err := os.Readlink("/proc/self/fd/" + strconv.Itoa(at))
	if err != nil {
		return name
	}
	return filepath.Join(dir, name)
}

func (r *Root) clearDead(in int, name string) error {
	dir, reach, err := inFolder(in, name)
	if err != nil {
		return err
	}
	if !r.isOurs(dir) {
		return nil
	}
	if !errors.Is(r.kernel().probe(reach), unix.ENOTCONN) {
		return fmt.Errorf("%s is already mounted, by a daemon that is up", dir)
	}
	r.Log.Warn("the volume of a daemon that is gone is taken off", "at", dir)
	_, err = r.kernel().unmountFUSE(reach)
	return err
}

func (r *Root) unmount(name string) (bool, error) {
	if err := checkName(name); err != nil {
		return false, err
	}
	in, err := r.openMountIn(false)
	if err != nil {
		return false, err
	}
	defer closeFD(in)
	dir, reach, err := inFolder(in, name)
	if err != nil {
		return false, err
	}
	if !r.isOurs(dir) {
		return false, fmt.Errorf("no volume of the daemon is mounted at %s", dir)
	}
	return r.kernel().unmountFUSE(reach)
}

func inFolder(in int, name string) (dir, reach string, err error) {
	reach = "/proc/self/fd/" + strconv.Itoa(in)
	at, err := os.Readlink(reach)
	if err != nil {
		return "", "", err
	}
	return filepath.Join(at, name), filepath.Join(reach, name), nil
}

func (r *Root) isOurs(dir string) bool {
	types, err := r.kernel().typesAt(dir)
	return err == nil && len(types) > 0 && types[len(types)-1] == mounttable.MountType
}
