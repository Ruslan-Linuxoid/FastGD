//go:build testhooks

package fstest

import (
	"net/http"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func Foreign(env *testenv.Env, name string, cut func(*driveemulator.File)) string {
	f := driveemulator.File{Name: name, MimeType: "text/plain", Parents: []string{env.Emu.Root()},
		Content: []byte("theirs")}
	cut(&f)
	return env.Emu.Put(f)
}

func WritesToDrive(env *testenv.Env) int {
	n := 0
	for _, r := range env.Emu.Requests() {
		if r.Method != http.MethodGet {
			n++
		}
	}
	return n
}
