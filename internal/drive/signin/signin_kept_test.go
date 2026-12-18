//go:build testhooks

package signin_test

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

func TestALoadAfterARefusedSignInEndsTheRefusal(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()

	if err := env.FS.Store().SetState(statekeys.LoginNeeded, "1"); err != nil {
		t.Fatal(err)
	}
	if err := env.FS.Store().DeleteState(statekeys.Loaded); err != nil {
		t.Fatal(err)
	}
	env.Restart()
	if st := fstest.ReadStatus(t, env); !st.LoginNeeded.IsZero() {
		t.Fatalf("after a load that went through status tells of a refused sign-in since %v", st.LoginNeeded)
	}
}
