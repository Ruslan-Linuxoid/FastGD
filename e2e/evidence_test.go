//go:build e2e

package e2e

import (
	"archive/tar"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const lostAndFound = "/Lost and Found (FastGD)"

func logLostNotes(t *testing.T, d *daemon) {
	t.Helper()
	var notes []string
	err := filepath.WalkDir(d.path(lostAndFound), func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || !strings.HasSuffix(p, " (note).txt") {
			return err
		}
		text, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		notes = append(notes, p+":\n"+string(text))
		return nil
	})
	switch {
	case os.IsNotExist(err):
		t.Log("Lost and Found holds nothing")
	case err != nil:
		t.Logf("notes of Lost and Found: %v", err)
	case len(notes) == 0:
		t.Log("Lost and Found holds no note")
	default:
		t.Logf("notes of Lost and Found:\n%s", strings.Join(notes, "\n"))
	}
}

func keepDaemonState(t *testing.T, d *daemon) {
	t.Helper()
	root := os.Getenv("FASTGD_E2E_COVER")
	if root == "" {
		return
	}
	top, _, _ := strings.Cut(t.Name(), "/")
	dir := filepath.Join(root, "_daemon")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Logf("database of the daemon: %v", err)
		return
	}
	f, err := os.CreateTemp(dir, top+".*.state.tar")
	if err != nil {
		t.Logf("database of the daemon: %v", err)
		return
	}
	defer func() { _ = f.Close() }()

	if err := f.Chmod(0o644); err != nil {
		t.Logf("database of the daemon: %v", err)
		return
	}
	w := tar.NewWriter(f)
	asService(t, "the database is in the cache of the service", func() {
		for _, name := range []string{"meta.db", "meta.db-wal", "meta.db-shm"} {
			if err := addToTar(w, filepath.Join(d.cache, name), name); err != nil && !os.IsNotExist(err) {
				t.Logf("database of the daemon: %v", err)
			}
		}
	})
	if err := w.Close(); err != nil {
		t.Logf("database of the daemon: %v", err)
		return
	}
	t.Logf("database of the daemon: %s", f.Name())
}

func addToTar(w *tar.Writer, path, name string) error {
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()

	st, err := src.Stat()
	if err != nil {
		return err
	}
	if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: st.Size(), ModTime: st.ModTime()}); err != nil {
		return err
	}
	_, err = io.CopyN(w, src, st.Size())
	return err
}
