//go:build testhooks

package upload_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestABrokenItemFailsWithAShortError(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Emu.Mkdir(env.Emu.Root(), "dir")
	env.Start()
	ino := env.MustResolve("dir").Ino

	if err := fstest.ExecSQL(filepath.Join(env.Dir, "meta.db"), fmt.Sprintf(
		`UPDATE items SET dirty = 1 WHERE ino = %d; INSERT INTO ops(ino, state) VALUES (%d, 0)`, ino, ino)); err != nil {
		t.Fatal(err)
	}
	env.Clock.Advance(20 * time.Minute)
	env.FS.SyncOnce(context.Background())
	it := fstest.Item(t, env, "dir")
	if !strings.Contains(it.LastError, "contradict") || strings.Contains(it.LastError, "Ino:") {
		t.Fatalf("the operation of the broken item failed with %q, want a short error", it.LastError)
	}
}
