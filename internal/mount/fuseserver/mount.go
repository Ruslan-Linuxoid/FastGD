package fuseserver

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/hanwen/go-fuse/v2/fuse"
	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
)

func Mount(dir string, c *filesystem.FS) (*fuse.Server, error) {
	opts := []string{"default_permissions"}
	if c.ReadOnly() {

		opts = append(opts, "ro")
	}
	srv, err := fuse.NewServer(newFS(c), dir, mountOptions(opts))
	if err != nil {
		return nil, fmt.Errorf("mount at %s: %w", dir, err)
	}
	go srv.Serve()
	if err := firstOpen(dir, srv.WaitMount()); err != nil {
		_ = Unmount(dir, false)
		return nil, err
	}
	return srv, nil
}

func MountDevice(dev *os.File, dir string, c *filesystem.FS) (*fuse.Server, error) {
	fd, err := unix.Dup(int(dev.Fd()))
	if cerr := dev.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, fmt.Errorf("the device of FUSE of the mount at %s: %w", dir, err)
	}

	srv, err := fuse.NewServer(newFS(c), "/dev/fd/"+strconv.Itoa(fd), mountOptions(nil))
	if err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("serve the mount at %s: %w", dir, err)
	}
	go srv.Serve()
	err = srv.WaitMount()
	if err == nil {

		err = pollHack(dir)
	}
	if err := firstOpen(dir, err); err != nil {
		return nil, err
	}
	return srv, nil
}

func newFS(c *filesystem.FS) *FS {
	return &FS{RawFileSystem: fuse.NewDefaultRawFileSystem(), core: c, dirs: map[uint64][]filesystem.DirEntry{}}
}

func mountOptions(opts []string) *fuse.MountOptions {
	return &fuse.MountOptions{
		FsName: fsName,
		Name:   fsName,

		AllowOther: true,
		Options:    opts,

		MaxReadAhead: 4096,

		MaxWrite: fuse.MAX_KERNEL_WRITE,
	}
}

const pollHackName = ".go-fuse-epoll-hack"

func pollHack(dir string) error {
	fd, err := syscall.Open(filepath.Join(dir, pollHackName), syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer func() { _ = syscall.Close(fd) }()

	_, _ = unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN | unix.POLLPRI | unix.POLLOUT}}, 0)
	return nil
}

func firstOpen(dir string, err error) error {
	if err == nil || errors.Is(err, syscall.EACCES) {
		return nil
	}
	return fmt.Errorf("the first open in the mount at %s: %w", dir, err)
}
