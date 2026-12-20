package daemon

import (
	"errors"
	"log/slog"
	"path/filepath"

	"github.com/hanwen/go-fuse/v2/fuse"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/fuseserver"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper/volume"
)

type mounter struct {
	helper *volume.Client
	log    *slog.Logger
}

func mounterOf(p privileges, log *slog.Logger) mounter {
	v := mounter{log: log}
	if p.helper != nil {
		v.helper = p.helper.Volume
	}
	return v
}

func (v mounter) prepare(dir string) error {
	if v.helper != nil {
		return nil
	}
	return prepareMountPoint(dir, v.log)
}

func (v mounter) mount(dir string, c *filesystem.FS) (*fuse.Server, error) {
	if v.helper == nil {
		return fuseserver.Mount(dir, c)
	}
	name := filepath.Base(dir)
	dev, err := v.helper.Mount(name, c.ReadOnly())
	if err != nil {
		return nil, err
	}
	srv, err := fuseserver.MountDevice(dev, dir, c)
	if err != nil {
		_, uerr := v.helper.Unmount(name)
		return nil, errors.Join(err, uerr)
	}
	return srv, nil
}

func (v mounter) unmount(srv *fuse.Server, dir string) {
	if v.helper == nil {
		unmount(srv, dir, v.log)
		return
	}
	detached, err := v.helper.Unmount(filepath.Base(dir))
	if err != nil {
		v.log.Error("unmount", "at", dir, "err", err)
		return
	}
	if detached {
		v.log.Warn("mount is busy, detached it", "at", dir)
		return
	}
	srv.Wait()
}
