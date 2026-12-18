//go:build testhooks

package saveover_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/filesystem/fstest"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
)

func creates(env *testenv.Env) int {
	n := 0
	for _, r := range env.Emu.Requests() {
		if r.Method == http.MethodPost && strings.HasSuffix(r.Path, "/files") {
			n++
		}
	}
	return n
}

func requireRenamedFileTookTheName(t *testing.T, env *testenv.Env, id string, before fstest.Tried, tmp uint64) {
	t.Helper()
	if got := env.Names(""); !slices.Equal(got, []string{"doc.txt"}) {
		t.Fatalf("root lists %q", got)
	}
	if a := env.MustResolve("doc.txt"); a.Ino != tmp {
		t.Fatalf("doc.txt has the inode %d, want that of the renamed file, %d", a.Ino, tmp)
	}
	if got := fstest.ReadAll(t, env, "doc.txt"); string(got) != "new content" {
		t.Fatalf("doc.txt reads %q", got)
	}
	if it := fstest.Item(t, env, "doc.txt"); it.ID != id || it.Mime != before.Mime {
		t.Fatalf("doc.txt is the file %s of type %q, want %s of type %q", it.ID, it.Mime, id, before.Mime)
	}
}

func TestSaveByRenameKeepsTheFileID(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
	env.Start()
	before := fstest.Item(t, env, "doc.txt")
	env.Emu.ResetRequests()
	fstest.WriteFile(t, env, "", "doc.tmp", []byte("new content"))
	tmp := env.MustResolve("doc.tmp").Ino
	fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
	requireRenamedFileTookTheName(t, env, id, before, tmp)
	fstest.UploadAll(t, env)
	fstest.RequireSaved(t, env, id, "doc.txt", "new content", 2)
	if n := creates(env); n != 0 {
		t.Fatalf("Drive got %d creations", n)
	}
	if n := len(env.Emu.All()); n != 1 {
		t.Fatalf("Drive holds %d items, want the one file", n)
	}
	env.Restart()
	if got := fstest.ReadAll(t, env, "doc.txt"); string(got) != "new content" {
		t.Fatalf("after a restart doc.txt reads %q", got)
	}
	if it := fstest.Item(t, env, "doc.txt"); it.ID != id || it.AheadOfDrive() {
		t.Fatalf("after a restart doc.txt is the file %s, changed here: %v", it.ID, it.AheadOfDrive())
	}
}

func TestSaveThroughGIOKeepsTheFileID(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("version 1"))
	env.Start()
	env.Emu.ResetRequests()
	save := func(content string) {
		fstest.WriteFile(t, env, "", ".goutputstream-A1B2C3", []byte(content))
		fstest.Rename(t, env, "", ".goutputstream-A1B2C3", "", "doc.txt")
	}
	for n := 2; n <= 4; n++ {
		content := fmt.Sprintf("version %d", n)
		save(content)
		if got := env.Names(""); !slices.Equal(got, []string{"doc.txt"}) {
			t.Fatalf("after save %d the root lists %q", n-1, got)
		}
		fstest.UploadAll(t, env)
		fstest.RequireSaved(t, env, id, "doc.txt", content, n)
	}
	if n := creates(env); n != 0 {
		t.Fatalf("Drive got %d creations", n)
	}

	save("version 5")
	save("version 6")
	fstest.UploadAll(t, env)
	fstest.RequireSaved(t, env, id, "doc.txt", "version 6", 5)
}

func TestSaveByMovingAsideMakesANewFile(t *testing.T) {
	t.Parallel()
	saves := map[string]func(t *testing.T, env *testenv.Env, content []byte){
		"JetBrains": func(t *testing.T, env *testenv.Env, content []byte) {
			fstest.WriteFile(t, env, "", "doc.txt___jb_tmp___", content)
			fstest.Rename(t, env, "", "doc.txt", "", "doc.txt___jb_old___")
			fstest.Rename(t, env, "", "doc.txt___jb_tmp___", "", "doc.txt")
			if err := env.FS.Names.Unlink(env.MustResolve("").Ino, "doc.txt___jb_old___"); err != nil {
				t.Fatal(err)
			}
		},
		"vim": func(t *testing.T, env *testenv.Env, content []byte) {
			fstest.Rename(t, env, "", "doc.txt", "", "doc.txt~")
			fstest.WriteFile(t, env, "", "doc.txt", content)
			if err := env.FS.Names.Unlink(env.MustResolve("").Ino, "doc.txt~"); err != nil {
				t.Fatal(err)
			}
		},
	}
	for editor, save := range saves {
		t.Run(editor, func(t *testing.T) {
			t.Parallel()
			env := testenv.New(t)
			id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("version 1"))
			env.Start()
			save(t, env, []byte("version 2"))
			if got := env.Names(""); !slices.Equal(got, []string{"doc.txt"}) {
				t.Fatalf("after the save the root lists %q", got)
			}
			fstest.UploadAll(t, env)
			if f, _ := env.Emu.Get(id); !f.Trashed || string(f.Content) != "version 1" {
				t.Fatalf("the file moved aside: trashed %v, content %q", f.Trashed, f.Content)
			}
			if f := fstest.InDrive(t, env, "doc.txt"); f.ID == id || string(f.Content) != "version 2" ||
				len(env.Emu.Revisions(f.ID)) != 1 {
				t.Fatalf("doc.txt in Drive is the file %s with %q", f.ID, f.Content)
			}
		})
	}
}

func TestSaveOverAFileChangedInDriveIsAConflict(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
	env.Start()
	fstest.WriteFile(t, env, "", "doc.tmp", []byte("mine"))
	fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
	env.Emu.Update(id, func(f *driveemulator.File) { f.Content = []byte("theirs") })
	fstest.UploadAll(t, env)
	if f, _ := env.Emu.Get(id); string(f.Content) != "theirs" || len(env.Emu.Revisions(id)) != 2 {
		t.Fatalf("Drive holds %q in %d revisions, want its own change alone", f.Content, len(env.Emu.Revisions(id)))
	}
	fstest.Poll(t, env)
	if got := fstest.ReadAll(t, env, "doc.txt"); string(got) != "theirs" {
		t.Fatalf("doc.txt reads %q, want Drive's version", got)
	}
	fstest.RequireShelved(t, env, "", "doc", ".txt", []byte("mine"))
}

func TestSaveOverAFileChangedHere(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
	env.Start()
	fh := fstest.OpenWriter(t, env, "doc.txt", 0)
	fstest.Write(t, env, fh, 0, []byte("edited here"))
	env.FS.Files.Release(fh)
	fstest.WriteFile(t, env, "", "doc.tmp", []byte("saved"))
	fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
	if got := fstest.ReadAll(t, env, "doc.txt"); string(got) != "saved" {
		t.Fatalf("doc.txt reads %q", got)
	}
	env.Restart()
	if got := fstest.ReadAll(t, env, "doc.txt"); string(got) != "saved" {
		t.Fatalf("after a restart doc.txt reads %q", got)
	}
	fstest.UploadAll(t, env)
	fstest.RequireSaved(t, env, id, "doc.txt", "saved", 2)
	n, err := filetree.Scalar[int64](env.FS.Store().Read(), "dirty bytes",
		`SELECT coalesce(sum(size), 0) FROM items WHERE dirty = 1 AND trashed = 0 AND lost = 0 AND service = 0`)
	if err != nil || n != 0 {
		t.Fatalf("%d bytes wait for Drive after the upload: %v", n, err)
	}
}

func TestSavedContentDriveNeverTakesGoesToLostAndFound(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	id := env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
	env.Start()
	fstest.WriteFile(t, env, "", "doc.tmp", []byte("new"))
	fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")
	env.Emu.SetUploadFault(func(string) int { return http.StatusForbidden })
	fstest.Rounds(env, 6)
	if got := fstest.ReadAll(t, env, "doc.txt"); string(got) != "old" {
		t.Fatalf("doc.txt reads %q, want Drive's version", got)
	}
	if it := fstest.Item(t, env, "doc.txt"); it.ID != id {
		t.Fatalf("doc.txt is the file %s, want %s", it.ID, id)
	}
	fstest.RequireShelved(t, env, "", "doc", ".txt", []byte("new"))
	if f, _ := env.Emu.Get(id); string(f.Content) != "old" || f.Trashed {
		t.Fatalf("Drive holds %q, trashed %v", f.Content, f.Trashed)
	}
}

func TestASaveOverAFileWaitingForATryTrashesTheOldFileIDAtOnce(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	env.Emu.WriteFile(env.Emu.Root(), "doc.txt", []byte("old"))
	env.Start()
	fh := fstest.OpenWriter(t, env, "doc.txt", 0)
	fstest.Write(t, env, fh, 0, []byte("edited here"))
	env.FS.Files.Release(fh)
	env.Emu.SetUploadFault(func(name string) int {
		if name == "doc.txt" {
			return http.StatusInternalServerError
		}
		return 0
	})
	fstest.Rounds(env, 1)
	if it := fstest.Item(t, env, "doc.txt"); it.Attempts == 0 {
		t.Fatal("scenario not built: the upload of doc.txt failed no try")
	}
	fstest.WriteFile(t, env, "", "doc.tmp", []byte("saved"))
	fstest.Rounds(env, 1)
	tmp := fstest.Item(t, env, "doc.tmp")
	if tmp.NeverTried() {
		t.Fatal("scenario not built: doc.tmp never went to Drive")
	}
	env.Emu.SetUploadFault(nil)
	fstest.Rename(t, env, "", "doc.tmp", "", "doc.txt")

	for range 3 {
		env.FS.SyncOnce(context.Background())
	}
	if f, ok := env.Emu.Get(tmp.ID); !ok || !f.Trashed {
		t.Fatalf("the fileId doc.tmp had is not in the trash of Drive within the wait of the failed try: %+v", f)
	}
}
