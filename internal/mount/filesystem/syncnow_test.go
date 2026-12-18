//go:build testhooks

package filesystem_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestASyncRightAfterTheStartPollsAndSends(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	fstest.Mkdir(t, env, "", "Work")
	fstest.Mkdir(t, env, "Work", "Docs")
	left, err := env.FS.SyncNow(context.Background())
	if err != nil || left != 0 {
		t.Fatalf("a sync right after the start: %d left, %v", left, err)
	}
	fstest.InDrive(t, env, "Work", "Docs")
}

func TestASyncWhosePollFailsTellsWhy(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Start()
	fstest.Mkdir(t, env, "", "Work")
	env.Emu.SetOffline(true)

	if err := env.FS.PollChanges(context.Background()); err == nil {
		t.Fatal("scenario not built: a poll went through off the network")
	}
	_, err := env.FS.SyncNow(context.Background())
	if err == nil || !strings.Contains(err.Error(), "poll Drive") {
		t.Fatalf("a sync off the network: %v", err)
	}
}
