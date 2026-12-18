//go:build e2e

package e2e

import (
	"path/filepath"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
)

func (d *daemon) path(p string) string {
	if top, ok := strings.CutPrefix(p, "/"); ok {
		return filepath.Join(d.mnt, top)
	}
	return filepath.Join(d.mnt, drivekinds.MyDriveName, p)
}

func (d *daemon) myDrive() string { return filepath.Join(d.mnt, drivekinds.MyDriveName) }
