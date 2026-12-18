//go:build testhooks

package fstest

import (
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/quota"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem"
)

func LoginNeeded(t *testing.T, fs *filesystem.FS) (time.Time, bool) {
	t.Helper()
	n, err := quota.ReadNotes(fs.Store().Read())
	if err != nil {
		t.Fatal(err)
	}
	return n.LoginNeeded, !n.LoginNeeded.IsZero()
}
