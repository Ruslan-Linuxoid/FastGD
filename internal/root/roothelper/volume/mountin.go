package volume

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func (r *Root) openMountIn(create bool) (int, error) {
	in, err := r.openOwned(unix.AT_FDCWD, r.MountIn, 0)
	if errors.Is(err, unix.ENOENT) {
		if to, lerr := os.Readlink(r.MountIn); lerr == nil {
			return -1, fmt.Errorf("mount_in %s is a link to %s, which is not there: plug in the disk it is on, "+
				"or set mount_in to a folder that is there, then run fastgd", r.MountIn, to)
		}
	}
	if err == nil || !create || !errors.Is(err, unix.ENOENT) {
		return in, err
	}
	above, err := unix.Open(filepath.Dir(r.MountIn), unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, fmt.Errorf("open the folder %s is in: %w", r.MountIn, err)
	}
	defer closeFD(above)
	var st unix.Stat_t
	if err := unix.Fstat(above, &st); err != nil {
		return -1, err
	}
	if int(st.Uid) != r.Owner {
		return -1, fmt.Errorf("%s is not there, and the folder it is in, %s, is of the user %d, not of the owner "+
			"of the mount %d: no folder of the owner is made there; make mount_in as the owner, or set it "+
			"to a folder of the owner, then run fastgd", r.MountIn, spelled(above, "."), st.Uid, r.Owner)
	}
	name := filepath.Base(r.MountIn)
	if err := r.makeOwned(above, name); err != nil {
		return -1, err
	}
	return r.openOwned(above, name, unix.O_NOFOLLOW)
}
