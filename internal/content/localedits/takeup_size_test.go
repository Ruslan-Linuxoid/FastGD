//go:build testhooks

package localedits_test

import (
	"os"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestAStartTakesTheSizeTheDiskHas(t *testing.T) {
	t.Parallel()
	for name, grow := range map[string]bool{"grown": true, "cut": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env := testenv.New(t)
			env.Start()
			fstest.WriteFile(t, env, "", "f.bin", testenv.RandomBytes(100000, 890))
			id := fstest.Item(t, env, "f.bin").ID
			if err := env.FS.Close(); err != nil {
				t.Fatal(err)
			}
			env.FS = nil
			want := int64(40000)
			if grow {
				appendBehindTheDatabase(t, env, id, testenv.RandomBytes(50000, 891))
				want = 150000
			} else if err := os.Truncate(fstest.ContentFile(env, id), want); err != nil {
				t.Fatal(err)
			}
			if _, err := env.Open(); err != nil {
				t.Fatal(err)
			}
			if got := env.MustResolve("f.bin").Size; got != want {
				t.Fatalf("the mount shows %d bytes, want the %d on the disk", got, want)
			}
			if it := fstest.Item(t, env, "f.bin"); it.Size != want || !it.Dirty {
				t.Fatalf("the database keeps %d bytes, dirty %v; want %d", it.Size, it.Dirty, want)
			}
		})
	}
}
