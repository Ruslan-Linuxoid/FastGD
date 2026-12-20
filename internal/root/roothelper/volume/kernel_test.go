package volume

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
)

type stand struct {
	*Root

	volumes, unmounted []string

	ours, dead, busy map[string]bool

	looked func()

	made func(at int, name string)

	stranger bool
}

func newStand(t *testing.T) *stand {
	t.Helper()
	in, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &stand{ours: map[string]bool{}, dead: map[string]bool{}, busy: map[string]bool{}}
	s.Root = &Root{MountIn: in, Owner: os.Getuid(), Group: os.Getgid(), DirMode: 0o755,
		Log: slog.New(slog.DiscardHandler), sys: fake{s}}
	return s
}

type fake struct{ s *stand }

func (k fake) typesAt(dir string) ([]string, error) {
	if k.s.looked != nil {
		defer k.s.looked()
	}
	if k.s.ours[dir] {
		return []string{mounttable.MountType}, nil
	}
	return nil, nil
}

func (fake) openFUSE() (*os.File, error) { return os.Open(os.DevNull) }

func (k fake) mountFUSE(target string, _ uintptr, _ bool, _, _ int) error {
	dir, err := os.Readlink(target)
	if err != nil {
		return err
	}
	k.s.volumes = append(k.s.volumes, dir)
	k.s.ours[dir] = true
	return nil
}

func (k fake) unmountFUSE(target string) (bool, error) {
	above, err := filepath.EvalSymlinks(filepath.Dir(target))
	if err != nil {
		return false, err
	}
	target = filepath.Join(above, filepath.Base(target))
	k.s.unmounted = append(k.s.unmounted, target)
	delete(k.s.ours, target)
	delete(k.s.dead, target)
	return k.s.busy[target], nil
}

func (k fake) probe(dir string) error {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	if k.s.dead[dir] {
		return unix.ENOTCONN
	}
	return nil
}

func (k fake) mkdirAt(at int, name string, mode uint32) error {
	if err := unix.Mkdirat(at, name, mode); err != nil {
		return err
	}
	if k.s.made != nil {
		k.s.made(at, name)
	}
	return nil
}

func (k fake) fstat(fd int, st *unix.Stat_t) error {
	if err := unix.Fstat(fd, st); err != nil {
		return err
	}
	if st.Mode&unix.S_IFMT == unix.S_IFDIR {
		st.Nlink = 1
		if k.s.stranger {
			st.Uid++
		}
	}
	return nil
}
