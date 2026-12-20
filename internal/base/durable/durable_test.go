package durable

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type recorder struct {
	osFiles

	calls []string
}

func (r *recorder) CreateTemp(dir, pattern string) (file, error) {
	f, err := r.osFiles.CreateTemp(dir, pattern)
	if err != nil {
		return nil, err
	}
	r.note("create new")
	return noted{f, r, "new"}, nil
}

func (r *recorder) Open(name string) (file, error) {
	f, err := r.osFiles.Open(name)
	if err != nil {
		return nil, err
	}
	r.note("open dir")
	return noted{f, r, "dir"}, nil
}

func (r *recorder) Rename(from, to string) error {
	r.note("rename new")
	return r.osFiles.Rename(from, to)
}

func (r *recorder) Link(from, to string) error {
	r.note("link new")
	return r.osFiles.Link(from, to)
}

func (r *recorder) Remove(name string) error {
	r.note("remove new")
	return r.osFiles.Remove(name)
}

func (r *recorder) note(call string) { r.calls = append(r.calls, call) }

type noted struct {
	file

	r    *recorder
	word string
}

func (n noted) Write(p []byte) (int, error) {
	n.r.note("write " + n.word)
	return n.file.Write(p)
}

func (n noted) Sync() error {
	n.r.note("sync " + n.word)
	return n.file.Sync()
}

func (n noted) Chmod(mode fs.FileMode) error {
	n.r.note("chmod " + n.word)
	return n.file.Chmod(mode)
}

func (n noted) Chown(uid, gid int) error {
	n.r.note("chown " + n.word)
	return n.file.Chown(uid, gid)
}

func (n noted) Close() error {
	n.r.note("close " + n.word)
	return n.file.Close()
}

func fillWith(data string) func(io.Writer) error {
	return func(w io.Writer) error {
		_, err := io.WriteString(w, data)
		return err
	}
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestWriteSyncsTheFileBeforeItsNameAndTheFolderAfter(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		replace bool
		name    []string
	}{
		{true, []string{"rename new"}},
		{false, []string{"link new", "remove new"}},
	} {
		r := &recorder{}
		path := filepath.Join(t.TempDir(), "f")
		if err := write(r, path, c.replace, fillWith("data"), nil); err != nil {
			t.Fatal(err)
		}
		want := slices.Concat([]string{"create new", "write new", "sync new", "close new"}, c.name,
			[]string{"open dir", "sync dir", "close dir"})
		if !slices.Equal(r.calls, want) {
			t.Errorf("replace %v makes the calls\n%s\nwant\n%s", c.replace,
				strings.Join(r.calls, ", "), strings.Join(want, ", "))
		}
	}
}

func TestAWriteThatFailsLeavesTheFileAsItWas(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "f")
	if err := WriteFile(path, []byte("old")); err != nil {
		t.Fatal(err)
	}
	broken := errors.New("the fill broke")
	err := Write(path, true, func(w io.Writer) error {
		_, _ = io.WriteString(w, "ne")
		return broken
	})
	if !errors.Is(err, broken) {
		t.Fatalf("the write ends with %v, want the error of the fill", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "old" {
		t.Errorf("the file holds %q, %v, want the old content", got, err)
	}
	if got := names(t, dir); !slices.Equal(got, []string{"f"}) {
		t.Errorf("the folder holds %v, want only f", got)
	}
}

func TestACreateAfterOneThatFailedGoes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "key")
	if err := Write(path, false, func(io.Writer) error { return errors.New("no room") }); err == nil {
		t.Fatal("a create whose fill fails goes")
	}
	if got := names(t, dir); len(got) != 0 {
		t.Fatalf("a failed create leaves %v", got)
	}
	if err := CreateFile(path, []byte("key")); err != nil {
		t.Fatalf("the create after a failed one: %v", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "key" {
		t.Errorf("the file holds %q, %v", got, err)
	}
}

func TestACreateOverAFileFailsAndLeavesIt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "key")
	if err := CreateFile(path, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := CreateFile(path, []byte("second")); !errors.Is(err, fs.ErrExist) {
		t.Errorf("a create over a file ends with %v, want fs.ErrExist", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "first" {
		t.Errorf("the file holds %q, %v, want the first content", got, err)
	}
	if got := names(t, dir); !slices.Equal(got, []string{"key"}) {
		t.Errorf("the folder holds %v, want only key", got)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("the file has the mode %v, want 0600", fi.Mode().Perm())
	}
}

func TestWriteOwnedSetsTheModeBeforeTheName(t *testing.T) {
	t.Parallel()
	r := &recorder{}
	path := filepath.Join(t.TempDir(), "f")
	err := write(r, path, true, fillWith("data"), func(f file) error {
		return errors.Join(f.Chmod(0o640), f.Chown(-1, -1))
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"create new", "write new", "chmod new", "chown new", "sync new", "close new", "rename new",
		"open dir", "sync dir", "close dir"}
	if !slices.Equal(r.calls, want) {
		t.Errorf("an owned write makes the calls\n%s\nwant\n%s", strings.Join(r.calls, ", "),
			strings.Join(want, ", "))
	}
	dir := filepath.Dir(path)
	if err := WriteOwned(path, []byte("whole"), 0o640, -1, -1); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if got, rerr := os.ReadFile(path); rerr != nil || string(got) != "whole" || err != nil || fi.Mode().Perm() != 0o640 {
		t.Fatalf("the file is %q, %v, %v; want whole, 0640", got, fi, errors.Join(rerr, err))
	}
	if n := names(t, dir); !slices.Equal(n, []string{"f"}) {
		t.Fatalf("the folder holds %v; want the file alone", n)
	}
}
