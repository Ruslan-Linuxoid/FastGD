//go:build testhooks

package fstest

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func Flagged(t *testing.T, notMine bool) (*testenv.Env, string, []byte) {
	t.Helper()
	env := testenv.New(t)
	content := testenv.RandomBytes(300<<10, 1360)
	id := env.Emu.Put(driveemulator.File{Name: "f.bin", MimeType: "application/octet-stream",
		Parents: []string{env.Emu.Root()},
		Content: content, Rights: driveemulator.Rights{Abusive: true, NotMine: notMine}})
	env.Start()
	env.Emu.ResetRequests()
	return env, id, content
}
