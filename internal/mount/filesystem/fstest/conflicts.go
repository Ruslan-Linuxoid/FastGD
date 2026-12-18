//go:build testhooks

package fstest

import (
	"bytes"
	"context"
	"errors"
	"path"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/daemon/readout"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
)

const LostDir = LostTop + "/" + drivekinds.MyDriveName

const LostTop = "/" + drivekinds.LostName

func HasLost(env *testenv.Env) bool { return there(env, LostTop) }

func there(env *testenv.Env, path string) bool {
	env.T.Helper()
	_, err := env.Resolve(path)
	if err != nil && !errors.Is(err, syscall.ENOENT) {
		env.T.Fatalf("resolve %q: %v", path, err)
	}
	return err == nil
}

func ConflictName(stem, ext string) *regexp.Regexp {
	return regexp.MustCompile(`^` + regexp.QuoteMeta(stem) + ` \(conflict \d{4}-\d{2}-\d{2} ` +
		`\d{2}-\d{2}-\d{2}\)` + regexp.QuoteMeta(ext) + `$`)
}

func Report(t *testing.T, env *testenv.Env) (id string, local []byte) {
	t.Helper()
	dir := env.Emu.Mkdir(env.Emu.Mkdir(env.Emu.Root(), "Reports"), "2026")
	inDrive := testenv.RandomBytes(64<<10, 400)
	id = env.Emu.WriteFile(dir, "a.odt", inDrive)
	env.Start()
	fh := OpenWriter(t, env, "Reports/2026/a.odt", 0)
	patch := testenv.RandomBytes(4096, 401)
	Write(t, env, fh, 8192, patch)
	env.FS.Files.Release(fh)
	local = append([]byte(nil), inDrive...)
	copy(local[8192:], patch)
	fh = OpenWriter(t, env, "Reports/2026/a.odt", 0)
	MustRead(t, env, fh, 0, len(local))
	env.FS.Files.Release(fh)
	env.Emu.ResetRequests()
	return id, local
}

const NoteSuffix = " (note).txt"

func IsNote(name string) bool {
	return strings.HasSuffix(name, NoteSuffix) || strings.Contains(name, " (note) (") && strings.HasSuffix(name,
		").txt")
}

func LostNames(env *testenv.Env, dir string) []string {
	var out []string
	for _, n := range env.Names(dir) {
		if !IsNote(n) {
			out = append(out, n)
		}
	}
	return out
}

func RequireNote(t *testing.T, env *testenv.Env, dir, name string) string {
	t.Helper()
	note := path.Join(dir, name+NoteSuffix)
	fh, err := env.FS.Files.Open(context.Background(), env.MustResolve(note).Ino, syscall.O_RDONLY)
	if err != nil {
		t.Fatalf("no note beside %s: %v", name, err)
	}
	text := string(MustRead(t, env, fh, 0, int(env.MustResolve(note).Size)))
	env.FS.Files.Release(fh)
	if !strings.Contains(text, "File: "+name+"\n") || !strings.Contains(text, "Was in Drive: ") || !strings.Contains(text,
		"Reason: ") {
		t.Fatalf("the note of %s says %q", name, text)
	}
	return text
}

func RequireShelved(t *testing.T, env *testenv.Env, dir, stem, ext string, want []byte) string {
	t.Helper()
	names := LostNames(env, LostDir+"/"+dir)
	if len(names) != 1 || !ConflictName(stem, ext).MatchString(names[0]) {
		t.Fatalf("%s/%s holds %q, want one conflict of %s%s", LostDir, dir, names, stem, ext)
	}
	RequireNote(t, env, path.Join(LostDir, dir), names[0])
	p := LostDir + "/" + dir + "/" + names[0]
	a := env.MustResolve(p)
	fh, err := env.FS.Files.Open(context.Background(), a.Ino, syscall.O_RDONLY)
	if err != nil {
		t.Fatal(err)
	}
	defer env.FS.Files.Release(fh)
	if got := MustRead(t, env, fh, 0, int(a.Size)); !bytes.Equal(got, want) {
		t.Fatalf("%s does not hold the local version", p)
	}
	return names[0]
}

func LostFiles(t *testing.T, env *testenv.Env) int {
	t.Helper()
	db, err := database.OpenReadOnly(env.Dir + "/meta.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	st, err := readout.ReadStatus(db, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	return st.LostFiles
}

func RequireNoLost(t *testing.T, env *testenv.Env) {
	t.Helper()
	if there(env, LostDir) {
		t.Fatalf("Lost and Found is there, holding %q", env.Names(LostDir))
	}
}
