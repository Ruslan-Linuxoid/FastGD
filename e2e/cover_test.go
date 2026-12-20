//go:build e2e

package e2e

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func coverEnv(t *testing.T) []string {
	t.Helper()
	root := os.Getenv("FASTGD_E2E_COVER")
	if root == "" {
		return nil
	}
	top, _, _ := strings.Cut(t.Name(), "/")
	dir := filepath.Join(root, top)
	coverFolder(t, dir)

	t.Setenv("GOCOVERDIR", dir)
	return []string{"GOCOVERDIR=" + dir}
}

func daemonLog(t *testing.T, out io.Writer) (w io.Writer, done func()) {
	t.Helper()
	root := os.Getenv("FASTGD_E2E_COVER")
	if root == "" {
		return out, func() {}
	}
	top, _, _ := strings.Cut(t.Name(), "/")
	dir := filepath.Join(root, "_daemon")
	coverFolder(t, dir)
	f := coverFile(t, dir, top+".*.log")
	return io.MultiWriter(out, f), func() { _ = f.Close() }
}

func helperLog(t *testing.T) (env []string, path string) {
	t.Helper()
	root := os.Getenv("FASTGD_E2E_COVER")
	if root == "" {
		return nil, ""
	}
	top, _, _ := strings.Cut(t.Name(), "/")
	dir := filepath.Join(root, "_daemon")
	coverFolder(t, dir)
	f := coverFile(t, dir, top+".*.helper.log")
	defer func() { _ = f.Close() }()
	return []string{"FASTGD_HELPER_LOG=" + f.Name()}, f.Name()
}

func followHelper(path string, out io.Writer, done <-chan struct{}) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	for {
		_, _ = io.Copy(out, f)
		select {
		case <-done:
			_, _ = io.Copy(out, f)
			return
		case <-fast.After(onFast(20 * time.Millisecond)):
		}
	}
}

func coverFolder(t *testing.T, dir string) {
	t.Helper()
	rooted(t, func() {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0o777); err != nil {
			t.Fatal(err)
		}
	})
}

func coverFile(t *testing.T, dir, pattern string) *os.File {
	t.Helper()
	var f *os.File
	rooted(t, func() {
		var err error
		if f, err = os.CreateTemp(dir, pattern); err != nil {
			t.Fatal(err)
		}
		if err := f.Chmod(0o644); err != nil {
			t.Fatal(err)
		}
	})
	return f
}
