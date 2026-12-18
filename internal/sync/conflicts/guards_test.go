//go:build testhooks

package conflicts_test

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestKernelHearsOfTheNoteOfAShelvedFile(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id, _ := fstest.Report(t, env)
		rec := &fstest.Recorder{}
		env.FS.SetNotifier(rec)
		env.Emu.Update(id, func(f *driveemulator.File) { f.Content = []byte("theirs") })
		fstest.Poll(t, env)
		dir := fstest.LostDir + "/Reports/2026"
		note := ""
		for _, name := range env.Names(dir) {
			if fstest.IsNote(name) {
				note = name
			}
		}
		if note == "" {
			t.Fatalf("scenario not built: %s holds %q and no note", dir, env.Names(dir))
		}
		parent := env.MustResolve(dir).Ino
		testenv.WaitUntil(t, func() bool { return fstest.Heard(rec, parent, note) })
	})
}
