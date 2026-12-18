//go:build testhooks

package drivechanges_test

import (
	"bytes"
	"fmt"
	"slices"
	"syscall"
	"testing"
	"testing/synctest"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
)

func TestChangeLeavesSimilarFolderAlone(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	emu := env.Emu
	ab := emu.Mkdir(emu.Root(), "a_b")
	axb := emu.Mkdir(emu.Root(), "aXb")
	changed := emu.WriteFile(ab, "f.bin", testenv.RandomBytes(1000, 24))
	neighbour := testenv.RandomBytes(1000, 25)
	emu.WriteFile(axb, "f.bin", neighbour)
	env.Start()
	fstest.ReadAll(t, env, "a_b/f.bin")
	fstest.ReadAll(t, env, "aXb/f.bin")
	rec := &fstest.Recorder{}
	env.FS.SetNotifier(rec)
	axbIno := env.MustResolve("aXb").Ino
	neighbourIno := env.MustResolve("aXb/f.bin").Ino

	emu.Update(changed, func(f *driveemulator.File) { f.Content = []byte("new") })
	fstest.Poll(t, env)
	emu.SetOffline(true)
	if got := fstest.ReadAll(t, env, "aXb/f.bin"); !bytes.Equal(got, neighbour) {
		t.Fatal("the neighbour folder's cached file is gone")
	}
	for _, e := range rec.Entries {
		if e == fmt.Sprintf("%d/f.bin", axbIno) {
			t.Fatalf("the neighbour folder got notification %s", e)
		}
	}
	for _, i := range rec.Inodes {
		if i == fmt.Sprintf("%d content=true", neighbourIno) || i == fmt.Sprintf("%d content=false", neighbourIno) {
			t.Fatalf("the neighbour file got notification %s", i)
		}
	}
}

func TestChildrenOfAFolderGoneFromDriveAreOutOfSight(t *testing.T) {
	t.Parallel()
	for name, gone := range map[string]func(env *testenv.Env, id string){
		"trashed": func(env *testenv.Env, id string) {
			env.Emu.Update(id, func(f *driveemulator.File) { f.Trashed = true })
		},
		"removed": func(env *testenv.Env, id string) { env.Emu.Delete(id) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				env := testenv.New(t)
				docs := env.Emu.Mkdir(env.Emu.Root(), "Docs")
				sub := env.Emu.Mkdir(docs, "sub")
				env.Emu.WriteFile(sub, "f.txt", []byte("inside"))
				env.Emu.WriteFile(env.Emu.Root(), "beside.txt", []byte("beside"))
				env.Start()
				fstest.ReadClosed(t, env, "Docs/sub/f.txt")
				gone(env, docs)
				fstest.Poll(t, env)
				if got := env.Names(""); !slices.Equal(got, []string{"beside.txt"}) {
					t.Fatalf("after the folder went the root lists %q", got)
				}
				for _, p := range []string{"Docs", "Docs/sub", "Docs/sub/f.txt"} {
					_, err := env.Resolve(p)
					testenv.RequireErrno(t, err, syscall.ENOENT)
				}
			})
		})
	}
}
