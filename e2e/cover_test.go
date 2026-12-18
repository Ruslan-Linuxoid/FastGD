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
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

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
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.CreateTemp(dir, top+".*.log")
	if err != nil {
		t.Fatal(err)
	}

	if err := f.Chmod(0o644); err != nil {
		t.Fatal(err)
	}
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
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.CreateTemp(dir, top+".*.helper.log")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := f.Chmod(0o644); err != nil {
		t.Fatal(err)
	}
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
		case <-time.After(20 * time.Millisecond):
		}
	}
}
