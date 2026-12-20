package daemon

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/signin"
)

func mountConfig(dir string) *config.Config {
	return &config.Config{MountIn: filepath.Join(dir, "in"), CacheDir: filepath.Join(dir, "cache"),
		TokenFile: filepath.Join(dir, "token.json")}
}

func noDrive(context.Context) (string, error) { return "", errors.New("no network") }

func driveTells(context.Context) (string, error) { return "drive@example.com", nil }

func discard() *slog.Logger { return slog.New(slog.DiscardHandler) }

func TestTheMountFolderIsNamedByTheEmail(t *testing.T) {
	dir := t.TempDir()
	cfg := mountConfig(dir)
	got, err := mountFolder(t.Context(), cfg, driveTells, 0, time.After, discard())
	if want := filepath.Join(dir, "in", "drive"); err != nil || got != want {
		t.Fatalf("with no email beside the token the mount folder is %q, %v; want %q", got, err, want)
	}

	got, err = mountFolder(t.Context(), cfg, noDrive, 0, time.After, discard())
	if want := filepath.Join(dir, "in", "drive"); err != nil || got != want {
		t.Fatalf("without the network the mount folder is %q, %v; want %q", got, err, want)
	}
	if err := signin.SaveEmail(cfg.TokenFile, "kept@example.com"); err != nil {
		t.Fatal(err)
	}
	got, err = mountFolder(t.Context(), cfg, noDrive, 0, time.After, discard())
	if want := filepath.Join(dir, "in", "kept"); err != nil || got != want {
		t.Fatalf("with the email beside the token the mount folder is %q, %v; want %q", got, err, want)
	}
}

func TestTheMountFolderNeedsAnEmailAndNoCacheInIt(t *testing.T) {
	dir := t.TempDir()
	cfg := mountConfig(dir)
	if _, err := mountFolder(t.Context(), cfg, noDrive, 0, time.After, discard()); err == nil ||
		!strings.Contains(err.Error(), "token.email") || !strings.Contains(err.Error(), "needs the network") {
		t.Fatalf("with no email the start answered %v", err)
	}
	cfg.CacheDir = filepath.Join(dir, "in", "you", "cache")
	if _, err := mountFolder(t.Context(), cfg, func(context.Context) (string, error) {
		return "you@example.com", nil
	}, 0, time.After, discard()); err == nil || !strings.Contains(err.Error(), "cache_dir") {
		t.Fatalf("with the cache inside the mount folder the start answered %v", err)
	}
}

func TestAMountFolderThatCannotBeMadeNamesItself(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root makes any folder")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	folder := filepath.Join(dir, "you")
	if err := makeMountFolder(folder); err == nil || !strings.Contains(err.Error(), "make "+folder+" and give it") {
		t.Fatalf("the start answered %v", err)
	}
}

func TestAnEmailWithASlashNamesNoMountFolder(t *testing.T) {
	dir := t.TempDir()
	cfg := mountConfig(dir)
	escape := func(context.Context) (string, error) { return "x/../../etc", nil }
	if _, err := mountFolder(t.Context(), cfg, escape, 0, time.After, discard()); err == nil {
		t.Fatal("an email with a slash from Drive named a mount folder")
	}
	if email, err := signin.ReadEmail(cfg.TokenFile); err != nil || email != "" {
		t.Fatalf("the email beside the token reads %q, %v; want none kept", email, err)
	}
	if err := signin.SaveEmail(cfg.TokenFile, "a/b"); err != nil {
		t.Fatal(err)
	}
	if _, err := mountFolder(t.Context(), cfg, driveTells, 0, time.After, discard()); err == nil {
		t.Fatal("an email with a slash beside the token named a mount folder")
	}
}

func TestAnEmailWithNoNameNamesNoMountFolder(t *testing.T) {
	for _, email := range []string{"@gmail.com", "x/y@gmail.com", ".@example.com", "..@example.com"} {
		tells := func(context.Context) (string, error) { return email, nil }
		if _, err := mountFolder(t.Context(), mountConfig(t.TempDir()), tells, 0, time.After, discard()); err == nil {
			t.Errorf("%q named a mount folder", email)
		}
	}
}

func TestTheEmailIsAskedAgainUntilTheNetworkIsBack(t *testing.T) {
	dir := t.TempDir()
	asks := 0
	offlineTwice := func(context.Context) (string, error) {
		if asks++; asks < 3 {
			return "", driveerrors.ErrStalled
		}
		return "drive@example.com", nil
	}
	var pauses []time.Duration
	at := func(d time.Duration) <-chan time.Time {
		pauses = append(pauses, d)
		c := make(chan time.Time, 1)
		c <- time.Time{}
		return c
	}
	got, err := mountFolder(t.Context(), mountConfig(dir), offlineTwice, time.Second, at, discard())
	if want := filepath.Join(dir, "in", "drive"); err != nil || got != want {
		t.Fatalf("after the network came back the mount folder is %q, %v; want %q", got, err, want)
	}
	if asks != 3 || len(pauses) != 2 || pauses[1] <= pauses[0] {
		t.Fatalf("Drive was asked %d times with the pauses %v, want 3 times with 2 growing pauses", asks, pauses)
	}
}
