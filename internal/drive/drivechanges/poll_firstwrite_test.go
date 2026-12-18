//go:build testhooks

package drivechanges_test

import (
	"context"
	"fmt"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestPollsBesideFirstWritesOfTheSameFilesEnd(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		env := testenv.New(t)
		const files = 12
		ids := make([]string, files)
		for i := range files {
			content := testenv.RandomBytes(256*fstest.Kib, uint64(50+i))
			ids[i] = env.Emu.WriteFile(env.Emu.Root(), fmt.Sprintf("f%d.bin", i), content)
		}
		env.Start()
		polled := make(chan struct{})
		go func() {
			defer close(polled)
			for i, id := range ids {
				env.Emu.Update(id, func(f *driveemulator.File) { f.Content = testenv.RandomBytes(256*fstest.Kib, uint64(90+i)) })
				_ = env.FS.PollChanges(context.Background())
			}
		}()
		written := make(chan struct{})
		go func() {
			defer close(written)
			for i := range files {
				fh, err := env.FS.Files.Open(context.Background(), env.MustResolve(fmt.Sprintf("f%d.bin", i)).Ino, syscall.O_RDWR)
				if err != nil {
					continue
				}
				_, _ = env.FS.Files.Write(context.Background(), fh, 1000, []byte("edit"))
				env.FS.Files.Release(fh)
			}
		}()
		for _, ch := range []chan struct{}{polled, written} {
			select {
			case <-ch:
			case <-time.After(time.Minute):
				t.Fatal("a poll or a first write waits for good")
			}
		}
	})
}
