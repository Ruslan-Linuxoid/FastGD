//go:build testhooks

package upload_test

import (
	"bytes"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func slipIn(env *testenv.Env, id string, times int, n *atomic.Int32) {
	var uploads atomic.Int32
	env.Front(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		if r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/upload/") &&
			strings.Contains(r.URL.Path, id) && uploads.Add(1) > 1 && n.Load() < int32(times) {
			seed := uint64(410 + n.Add(1))
			env.Emu.Update(id, func(f *driveemulator.File) { f.Content = testenv.RandomBytes(10000, seed) })
		}
		env.Emu.ServeHTTP(w, r)
	}))
}

func TestAVersionThatCameWhileTheOvertakenOneWentBackStays(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id, local := fstest.Report(t, env)
		var n atomic.Int32
		slipIn(env, id, 1, &n)
		overtake(t, env, func() {
			env.Emu.Update(id, func(f *driveemulator.File) { f.Content = testenv.RandomBytes(10000, 403) })
		})
		if n.Load() != 1 {
			t.Fatal("scenario not built: no version came in while the overtaken one went back")
		}
		if f, _ := env.Emu.Get(id); !bytes.Equal(f.Content, testenv.RandomBytes(10000, 411)) {
			t.Fatal("the version that came in while the overtaken one went back is not under the name in Drive")
		}
		fstest.RequireShelved(t, env, "Reports/2026", "a", ".odt", local)
	})
}

func TestVersionsComingInAtEveryReturnStopAtTheThird(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id, local := fstest.Report(t, env)
		var n atomic.Int32
		slipIn(env, id, 10, &n)
		overtake(t, env, func() {
			env.Emu.Update(id, func(f *driveemulator.File) { f.Content = testenv.RandomBytes(10000, 403) })
		})
		if n.Load() != 3 {
			t.Fatalf("%d versions came in while versions went back, want 3: one at each return", n.Load())
		}
		if got := env.Logs("versions came in while each of the last ones went back"); len(got) != 1 {
			t.Fatalf("the log tells of the returns that stopped %d times, want once: %q", len(got), got)
		}
		if f, _ := env.Emu.Get(id); !bytes.Equal(f.Content, testenv.RandomBytes(10000, 412)) {
			t.Fatal("the last version sent back is not under the name in Drive")
		}
		fstest.RequireShelved(t, env, "Reports/2026", "a", ".odt", local)
	})
}
