package roothelper

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
)

type fakeKernel struct{ th *testHelper }

func (k fakeKernel) typesAt(dir string) ([]string, error) {
	if k.th.ours[mounttable.Reached(dir)] {
		return []string{mounttable.MountType}, nil
	}
	return nil, nil
}

func (k fakeKernel) mount(source, target string) error {
	folder, err := os.Readlink(source)
	if err != nil {
		return err
	}
	if strings.HasSuffix(folder, " (deleted)") {
		return unix.ENOENT
	}
	place, err := os.Readlink(target)
	if err != nil {
		place = target
	}
	k.th.mounted = append(k.th.mounted, [2]string{folder, place})
	return nil
}

func (k fakeKernel) unmount(target string) error {
	above, err := filepath.EvalSymlinks(filepath.Dir(target))
	if err != nil {
		return err
	}
	k.th.unmounted = append(k.th.unmounted, filepath.Join(above, filepath.Base(target)))
	return nil
}

func (k fakeKernel) statx(fd int, st *unix.Statx_t) error {
	if k.th.statx != nil {
		return k.th.statx(fd, st)
	}
	return statxPlace(fd, st)
}

func on(step string, do func(rest string)) func(string) error {
	return func(at string) error {
		if rest, ok := strings.CutPrefix(at, step); ok {
			do(rest)
		}
		return nil
	}
}
