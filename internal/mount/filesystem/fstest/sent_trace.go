//go:build testhooks

package fstest

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/seal/encryption"
)

func EditAt(t *testing.T, env *testenv.Env, content []byte, text string) {
	t.Helper()
	fh := OpenWriter(t, env, "f.bin", 0)
	Write(t, env, fh, 1<<20, []byte(text))
	if err := env.FS.Files.Fsync(fh); err != nil {
		t.Fatal(err)
	}
	env.FS.Files.Release(fh)
	copy(content[1<<20:], text)
}

func SendOnce(env *testenv.Env) {
	env.Clock.Advance(20 * time.Minute)
	env.FS.SyncOnce(context.Background())
}

func RequireNoConflict(t *testing.T, env *testenv.Env) {
	t.Helper()
	if there(env, LostDir) {
		for _, name := range LostNames(env, LostDir) {
			if ConflictName("f", ".bin").MatchString(name) {
				t.Fatalf("the file went to Lost and Found as %q", name)
			}
		}
	}
	if left, _ := filepath.Glob(filepath.Join(env.Dir, "sealed", "*.sent")); len(left) > 0 {
		t.Fatalf("traces stay after the uploads were recorded: %v", left)
	}
}

func Opened(t *testing.T, key *encryption.Key, sealed []byte) []byte {
	t.Helper()
	r, size, err := key.Open(bytes.NewReader(sealed), int64(len(sealed)))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(io.NewSectionReader(r, 0, size))
	if err != nil {
		t.Fatal(err)
	}
	return out
}
