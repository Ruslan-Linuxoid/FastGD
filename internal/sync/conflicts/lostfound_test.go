//go:build testhooks

package conflicts_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestStartFinishesAMoveToLostAndFoundThatAKillCut(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id, local := fstest.Report(t, env)
	theirs := testenv.RandomBytes(64<<10, 440)
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = theirs })
	fstest.Poll(t, env)
	as := fstest.RequireShelved(t, env, "Reports/2026", "a", ".odt", local)
	moved := fstest.Item(t, env, fstest.LostDir+"/Reports/2026/"+as).ID
	if err := env.FS.Close(); err != nil {
		t.Fatal(err)
	}
	env.FS = nil
	content := func(id string) string { return fstest.ContentFile(env, id) }
	if err := os.MkdirAll(filepath.Dir(content(id)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(content(moved), content(id)); err != nil {
		t.Fatal(err)
	}
	insert := `INSERT INTO shelf(took, had) VALUES ('` + moved + `', '` + id + `')`
	if err := fstest.ExecSQL(env.Dir+"/meta.db", insert); err != nil {
		t.Fatal(err)
	}
	env.Start()
	if got := fstest.ReadAll(t, env, "Reports/2026/a.odt"); !bytes.Equal(got, theirs) {
		t.Fatal("the file does not read as Drive's version")
	}
	fstest.RequireShelved(t, env, "Reports/2026", "a", ".odt", local)
}
