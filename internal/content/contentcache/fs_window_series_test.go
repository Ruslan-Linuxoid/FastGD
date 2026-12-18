//go:build testhooks

package contentcache_test

import (
	"fmt"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestChangedFileFetchesWhatIsReadAlone(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	fstest.EditedFromDrive(t, env, 4*fstest.Mib, 3*fstest.Mib, 8)
	fh := fstest.OpenFile(t, env, "f.bin")
	for off := int64(0); off < 4*64*fstest.Kib; off += 64 * fstest.Kib {
		fstest.MustRead(t, env, fh, off, 64*fstest.Kib)
	}
	for _, r := range fstest.MediaRanges(env) {
		var from, to int64
		if _, err := fmt.Sscanf(r, "bytes=%d-%d", &from, &to); err != nil || to >= 4*64*fstest.Kib {
			t.Fatalf("a series of reads of a changed file downloads %s", r)
		}
	}
}
