package mounttable

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

const MountType = "fuse.fastgd"

const MountSource = "fastgd"

type Table struct{}

func (Table) IsOurs(dir string) bool {
	types, err := At(dir)
	return err == nil && len(types) > 0 && types[len(types)-1] == MountType
}

func (Table) Top(dir string) (Mount, error) { return Top(dir) }

func At(dir string) ([]string, error) {
	mounts, err := at(dir)
	types := make([]string, 0, len(mounts))
	for _, m := range mounts {
		types = append(types, m.Type)
	}
	return types, err
}

var errNoMount = errors.New("no file system is mounted at the folder")

type Mount struct {
	Dev uint64

	Root string

	Type string
}

func Top(dir string) (Mount, error) {
	mounts, err := at(dir)
	if err != nil {
		return Mount{}, err
	}
	if len(mounts) == 0 {
		return Mount{}, fmt.Errorf("%s: %w", dir, errNoMount)
	}
	return mounts[len(mounts)-1], nil
}

func Reached(path string) string {
	path = filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	above := filepath.Dir(path)
	if above == path {
		return path
	}
	return filepath.Join(Reached(above), filepath.Base(path))
}

func at(dir string) ([]Mount, error) {
	dir = Reached(dir)
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	var mounts []Mount
	for line := range strings.SplitSeq(string(data), "\n") {

		fields := strings.Fields(line)
		if len(fields) < 7 || unescape(fields[4]) != dir {
			continue
		}
		i := slices.Index(fields[6:len(fields)-1], "-")
		major, minor, ok := strings.Cut(fields[2], ":")
		maj, errMaj := strconv.ParseUint(major, 10, 32)
		mnr, errMin := strconv.ParseUint(minor, 10, 32)
		if i < 0 || !ok || errMaj != nil || errMin != nil {
			continue
		}
		mounts = append(mounts, Mount{Dev: unix.Mkdev(uint32(maj), uint32(mnr)), Root: unescape(fields[3]),
			Type: fields[6+i+1]})
	}
	return mounts, nil
}

func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+4 <= len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
