package daemon

import (
	"errors"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/fuseserver"
)

var errNoFUSE = errors.New("FUSE 3 is not installed: install the package fuse3 of your distribution")

func checkFUSE(look func(string) (string, error)) error {
	for _, p := range fuseserver.Helpers {
		if _, err := look(p); err == nil {
			return nil
		}
	}
	return errNoFUSE
}

func lookFUSE(name string) (string, error) { return fuseserver.LookIn(fuseserver.HelperFallback, name) }
