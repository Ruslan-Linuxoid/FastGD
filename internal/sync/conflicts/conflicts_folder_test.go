//go:build testhooks

package conflicts_test

import (
	"bytes"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestWriteIntoAFileDriveTrashedGoesToLostAndFound(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	content := testenv.RandomBytes(8192, 430)
	id := env.Emu.WriteFile(env.Emu.Root(), "f.txt", content)
	env.Start()
	fh := fstest.OpenWriter(t, env, "f.txt", 0)
	fstest.ReadAll(t, env, "f.txt")
	env.Emu.Update(id, func(f *driveemulator.File) { f.Trashed = true })
	fstest.Poll(t, env)
	patch := testenv.RandomBytes(4096, 431)
	fstest.Write(t, env, fh, 0, patch)
	env.FS.Files.Release(fh)
	copy(content, patch)
	fstest.UploadAll(t, env)
	fstest.RequireShelved(t, env, "", "f", ".txt", content)
	if f, _ := env.Emu.Get(id); !f.Trashed || bytes.Equal(f.Content, content) {
		t.Fatal("the write went to the file in Drive's trash, or took it out")
	}
}
