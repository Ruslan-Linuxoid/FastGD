package sparse

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/diskio"
)

type Puncher interface {
	PunchHole(fd int, off, n int64) error
}

type System struct{}

func (System) PunchHole(fd int, off, n int64) error {
	return unix.Fallocate(fd, unix.FALLOC_FL_PUNCH_HOLE|unix.FALLOC_FL_KEEP_SIZE, off, n)
}

const maxUnit = 16 << 20

const probeAt = 2 * maxUnit

func FindUnit(dir string, cut Puncher) (int64, error) {
	fd, err := os.CreateTemp(dir, ".punch-*")
	if err != nil {
		return 0, err
	}
	defer os.Remove(fd.Name())
	defer fd.Close()
	if err := writeProbe(fd); err != nil {
		return 0, err
	}
	data, found, err := probeUnit(dir, fd)
	if err != nil {
		return 0, err
	}

	if err := cut.PunchHole(int(fd.Fd()), data, found); err != nil {
		return 0, fmt.Errorf("%s is on a file system that cannot cut holes into files: %w", dir, err)
	}

	if again, err := unix.Seek(int(fd.Fd()), 0, unix.SEEK_DATA); !errors.Is(err, unix.ENXIO) {

		return 0, fmt.Errorf("%s is on a file system that cuts no hole of %d bytes: data stays at %d (%v)", dir, found, again,
			err)
	}
	return found, nil
}

func writeProbe(fd *os.File) error {
	const length = 4 * maxUnit
	if err := fd.Truncate(length); err != nil {
		return err
	}
	if _, err := diskio.WriteAt(fd, []byte{1}, probeAt, diskio.Background); err != nil {
		return err
	}
	return diskio.Sync(fd, diskio.Background)
}

func probeUnit(dir string, fd *os.File) (data, found int64, err error) {
	data, err = unix.Seek(int(fd.Fd()), 0, unix.SEEK_DATA)
	if err != nil {
		return 0, 0, fmt.Errorf("%s is on a file system that does not tell where the holes of a file are: %w", dir, err)
	}
	hole, err := unix.Seek(int(fd.Fd()), data, unix.SEEK_HOLE)
	if err != nil {
		return 0, 0, fmt.Errorf("%s is on a file system that does not tell where the holes of a file are: %w", dir, err)
	}
	found = hole - data
	if data > 2*maxUnit || hole <= 2*maxUnit || !Countable(found) || data%found != 0 {
		return 0, 0, fmt.Errorf("%s is on a file system that keeps no holes the cache can count by: one byte written at %d "+
			"of a file of holes shows as data from %d to %d", dir, int64(probeAt), data, hole)
	}
	return data, found, nil
}

func Countable(u int64) bool {
	return u >= DefaultUnit && u <= maxUnit && u%DefaultUnit == 0
}

func Agree(found int64) (first bool, held int64) {
	first = unit.CompareAndSwap(0, found)
	return first, unit.Load()
}

func Forget() { unit.Store(0) }
