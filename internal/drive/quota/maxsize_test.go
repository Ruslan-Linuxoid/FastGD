//go:build testhooks

package quota_test

import (
	"context"
	"errors"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/quota"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestAFilePastWhatDriveHoldsIsTooBig(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	ino, fh := fstest.CreateFile(t, env, "", "big.bin")
	ctx := context.Background()
	for _, size := range []int64{quota.MaxFileSize + 1, 999999999999999} {
		if err := env.FS.Files.Truncate(ctx, ino, size); !errors.Is(err, syscall.EFBIG) {
			t.Errorf("truncate to %d: %v, want EFBIG", size, err)
		}
	}
	if _, err := env.FS.Files.Write(ctx, fh, quota.MaxFileSize, []byte("x")); !errors.Is(err, syscall.EFBIG) {
		t.Errorf("a write past what Drive holds: %v, want EFBIG", err)
	}
	if logs := env.Logs("the mount takes no more content"); len(logs) != 0 {
		t.Errorf("a size too big turned the mount read-only: %q", logs)
	}
	fstest.Write(t, env, fh, 0, []byte("still takes content"))
}
