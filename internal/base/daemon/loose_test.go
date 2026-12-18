package daemon

import (
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

func writeMode(t *testing.T, path string, perm os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte("{}"), perm); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, perm); err != nil {
		t.Fatal(err)
	}
}

func TestAStartAsRootWarnsOfTheFilesOpenToOthers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := &config.Config{File: filepath.Join(dir, "config.toml"), CacheDir: dir,
		ClientIDFile: filepath.Join(dir, "client_id.json"), TokenFile: filepath.Join(dir, "token.json"),
		UID: uint32(os.Getuid())}
	writeMode(t, cfg.File, 0o644)
	writeMode(t, filepath.Join(dir, folderlist.ListFile), 0o600)
	writeMode(t, cfg.ClientIDFile, 0o644)
	writeMode(t, cfg.TokenFile, 0o640)
	var log strings.Builder
	warnLoose(cfg, []uint32{cfg.UID}, slog.New(slog.NewTextHandler(&log, nil)))
	warned := strings.Count(log.String(), "open to other users")
	if warned != 1 || !strings.Contains(log.String(), cfg.TokenFile) {
		t.Fatalf("the warnings of a start as root:\n%s", log.String())
	}
	writeMode(t, cfg.File, 0o664)
	log.Reset()
	warnLoose(cfg, []uint32{cfg.UID}, slog.New(slog.NewTextHandler(&log, nil)))
	if !strings.Contains(log.String(), cfg.File) {
		t.Fatalf("a config the group may write is not told:\n%s", log.String())
	}
}

func TestALinkOrAFileOfAnotherOwnerIsOpenToOthers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file, link := filepath.Join(dir, "token.json"), filepath.Join(dir, "link.json")
	writeMode(t, file, 0o600)
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	me := uint32(os.Getuid())
	if err := looseFile(file, []uint32{0, me}, othersRead); err != nil {
		t.Fatalf("a file of its own: %v", err)
	}
	if err := looseFile(link, []uint32{0, me}, othersRead); err == nil {
		t.Fatal("a link passes")
	}
	if err := looseFile(file, []uint32{me + 1}, othersRead); err == nil {
		t.Fatal("a file of another owner passes")
	}
}

func TestAStartAsAUserTrustsThatUserAndTheUIDOfTheConfig(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{UID: 1000}
	for runAs, want := range map[string][]uint32{"": {1000}, "root": {1000, 0}} {
		got, err := daemonUsers(cfg, runAs)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("the users of the daemon with --user %q: %v, %v", runAs, got, err)
		}
	}
	if _, err := daemonUsers(cfg, "no-such-user-of-fastgd"); err == nil {
		t.Fatal("a user that is not there is found")
	}
}

func TestTheFilesOfAUserOfTheDaemonPass(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	mine := uint32(os.Getuid())
	cfg := &config.Config{CacheDir: dir, TokenFile: filepath.Join(dir, "token.json"), UID: mine + 1}
	writeMode(t, filepath.Join(dir, folderlist.ListFile), 0o600)
	writeMode(t, cfg.TokenFile, 0o600)
	var log strings.Builder
	warnLoose(cfg, []uint32{mine + 1, mine}, slog.New(slog.NewTextHandler(&log, nil)))
	if log.Len() != 0 {
		t.Fatalf("the files of a user of the daemon are told:\n%s", log.String())
	}
	warnLoose(cfg, []uint32{mine + 1, mine + 2}, slog.New(slog.NewTextHandler(&log, nil)))
	if mine != 0 && strings.Count(log.String(), "open to other users") != 2 {
		t.Fatalf("the files of a third user:\n%s", log.String())
	}
}
