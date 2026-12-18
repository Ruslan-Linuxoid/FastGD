package folderlist

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
)

var ErrNotApproved = errors.New("the place is not approved by root: sudo fastgd mount add approves it")

var ErrPlaceTaken = errors.New("the place is taken")

func CheckPlace(target string) (missing bool, err error) {
	if !filepath.IsAbs(target) {
		return false, fmt.Errorf("%s: %w: not an absolute path", target, ErrPlaceTaken)
	}
	fi, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		parent, perr := os.Stat(filepath.Dir(target))
		if perr != nil || !parent.IsDir() {
			return false, fmt.Errorf("%s: %w: the folder it would be made in is not there", target, ErrPlaceTaken)
		}
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return false, checkFolder(target, fi)
}

func checkFolder(target string, fi os.FileInfo) error {
	if !fi.IsDir() {
		return fmt.Errorf("%s: %w: not a folder", target, ErrPlaceTaken)
	}
	if types, err := mounttable.At(target); err != nil || len(types) > 0 {
		return fmt.Errorf("%s: %w: something is mounted there", target, ErrPlaceTaken)
	}
	if empty, err := isEmpty(target); err != nil || !empty {
		return fmt.Errorf("%s: %w: the folder is not empty", target, ErrPlaceTaken)
	}
	return nil
}

func isEmpty(dir string) (bool, error) {
	f, err := os.Open(dir)
	if err != nil {
		return false, err
	}
	defer f.Close()
	_, err = f.Readdirnames(1)
	if errors.Is(err, io.EOF) {
		return true, nil
	}
	return false, err
}

func Within(path, dir string) bool { return path == dir || strings.HasPrefix(path, dir+"/") }

func PlaceOf(target string) string {
	target = filepath.Clean(target)
	if above, err := filepath.EvalSymlinks(filepath.Dir(target)); err == nil {
		return filepath.Join(above, filepath.Base(target))
	}
	return target
}

func AtPlace(target, asked string) bool {
	return target == filepath.Clean(asked) || target == PlaceOf(asked)
}
