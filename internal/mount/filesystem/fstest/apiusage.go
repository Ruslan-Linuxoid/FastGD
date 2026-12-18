//go:build testhooks

package fstest

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/daemon/readout"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

func ReadStatus(t *testing.T, env *testenv.Env) readout.Status {
	t.Helper()
	ro, err := database.OpenReadOnly(filepath.Join(env.Dir, "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	st, err := readout.ReadStatus(ro, env.Clock.Now().Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return st
}
