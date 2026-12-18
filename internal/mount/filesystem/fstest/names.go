//go:build testhooks

package fstest

import (
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func Dups(env *testenv.Env) []string {
	ids := make([]string, 0, 3)
	for i, c := range []string{"oldest", "middle", "newest"} {
		ids = append(ids, env.Emu.Put(driveemulator.File{
			Name: "IMG.jpg", MimeType: "image/jpeg", Parents: []string{env.Emu.Root()},
			Content: []byte(c), Created: testenv.Epoch().Add(time.Duration(i-3) * time.Hour),
		}))
	}
	return ids
}
