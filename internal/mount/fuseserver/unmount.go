package fuseserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
)

var Helpers = []string{"fusermount3", "fusermount"}

const HelperFallback = "/bin"

func LookIn(fallback, name string) (string, error) {
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	return exec.LookPath(filepath.Join(fallback, name))
}

var errNoHelper = errors.New("no program of FUSE is installed")

func Unmount(dir string, lazy bool) error {

	name := "fusermount3"
	prog, err := LookIn(HelperFallback, name)
	if err != nil {
		name = "fusermount"
		if prog, err = LookIn(HelperFallback, name); err != nil {
			return errNoHelper
		}
	}
	args := []string{"-u", dir}
	if lazy {
		args = []string{"-u", "-z", dir}
	}

	cmd := exec.CommandContext(context.Background(), name, args...)

	cmd.Path, cmd.Err = prog, nil
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, bytes.TrimSpace(out))
	}
	return nil
}
