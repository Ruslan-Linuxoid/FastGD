//go:build testhooks

package fstest

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

const MixedSize = 2 << 20

func SwapAtCut(env *testenv.Env, id string, seed uint64) []byte {
	next := testenv.RandomBytes(MixedSize, seed)
	env.Emu.Media.CutMedia(1, MixedSize/2)
	env.Emu.Media.OnMediaCut(func() {
		env.Emu.Media.OnMediaCut(nil)
		env.Emu.Update(id, func(f *driveemulator.File) { f.Content = next })
	})
	return next
}

func WithoutRevision(t *testing.T, env *testenv.Env) {
	t.Helper()
	ino := Item(t, env, "f.bin").Ino
	if err := env.FS.Store().InTx("forget the revision", func(tx database.Tx) error {
		_, err := tx.Exec(`UPDATE items SET rev = '' WHERE ino = ?`, ino)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func MediaGets(env *testenv.Env) int {
	n := 0
	for _, r := range env.Emu.Requests() {
		if r.Method == http.MethodGet && r.Query.Get("alt") == "media" {
			n++
		}
	}
	return n
}

func MetaGets(env *testenv.Env, id string) int {
	n := 0
	for _, r := range env.Emu.Requests() {
		if r.Method == http.MethodGet && strings.HasSuffix(r.Path, "/files/"+id) && r.Query.Get("alt") != "media" {
			n++
		}
	}
	return n
}
