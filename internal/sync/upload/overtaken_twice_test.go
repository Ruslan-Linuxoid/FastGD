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

func TestTheLastOfTwoVersionsOvertakingAnUploadStays(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id, local := fstest.Report(t, env)
		last := testenv.RandomBytes(10000, 404)
		overtake(t, env, func() {
			env.Emu.Update(id, func(f *driveemulator.File) { f.Content = testenv.RandomBytes(10000, 403) })
			fstest.Poll(t, env)
			env.Emu.Update(id, func(f *driveemulator.File) { f.Content = last })
		})
		if f, _ := env.Emu.Get(id); !bytes.Equal(f.Content, last) {
			t.Fatal("the last version from elsewhere is not under the name in Drive")
		}
		fstest.RequireShelved(t, env, "Reports/2026", "a", ".odt", local)
	})
}

func TestAVersionWrittenAfterAnOvertakenUploadStays(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		id, local := fstest.Report(t, env)
		after := testenv.RandomBytes(10000, 405)
		var listed atomic.Bool
		env.Front(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

			if strings.HasSuffix(r.URL.Path, "/revisions") && !listed.Swap(true) {
				env.Emu.Update(id, func(f *driveemulator.File) { f.Content = after })
			}
			env.Emu.ServeHTTP(w, r)
		}))
		overtake(t, env, func() {
			env.Emu.Update(id, func(f *driveemulator.File) { f.Content = testenv.RandomBytes(10000, 403) })
		})
		if !listed.Load() {
			t.Fatal("scenario not built: the upload listed no revisions")
		}
		if f, _ := env.Emu.Get(id); !bytes.Equal(f.Content, after) {
			t.Fatal("the version written after the upload is not under the name in Drive")
		}
		fstest.RequireShelved(t, env, "Reports/2026", "a", ".odt", local)
	})
}
