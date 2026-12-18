//go:build testhooks

package upload_test

import (
	"bytes"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/contentcache"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/recovery"
)

func TestAVersionWrittenOverGoesBackThroughTheCache(t *testing.T) {
	t.Parallel()
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		fstest.SealedDrive(t, env)
		id := env.Emu.WriteFile(env.Emu.Root(), "w.txt", []byte("from the web"))
		fstest.Poll(t, env)
		held := filepath.Join(recovery.ContentDir(env.Dir), contentcache.HeldPrefix+"*")
		var during atomic.Int32
		env.Front(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.Contains(r.URL.Path, "/revisions/") && r.URL.Query().Get("alt") == "media" {
				found, _ := filepath.Glob(held)
				during.Store(int32(len(found)))
			}
			env.Emu.ServeHTTP(w, r)
		}))
		theirs := []byte("from the web again")
		overtake(t, env, func() { env.Emu.Update(id, func(f *driveemulator.File) { f.Content = theirs }) })
		if f, _ := env.Emu.Get(id); !bytes.Equal(f.Content, theirs) {
			t.Fatalf("Drive holds %q under the name, want the version from the web", f.Content)
		}
		if during.Load() != 1 {
			t.Fatalf("while the version from the web came down the cache held %d files, want 1", during.Load())
		}
		if left, _ := filepath.Glob(held); len(left) > 0 {
			t.Fatalf("the files held for the version from the web stay: %v", left)
		}
	})
}
