package fuseserver

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
	"github.com/hanwen/go-fuse/v2/fuse"
)

func TestAnItemHasOneLinkAndARemovedOneNone(t *testing.T) {
	t.Parallel()
	for removed, want := range map[bool]uint32{false: 1, true: 0} {
		var out fuse.Attr
		fillAttr(filesystem.Attr{Ino: 2, Removed: removed}, &out)
		if out.Nlink != want {
			t.Errorf("removed %v: nlink %d, want %d", removed, out.Nlink, want)
		}
	}
}
