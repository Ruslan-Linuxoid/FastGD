package daemon

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
)

func waitConfig(t *testing.T, dir, text string) *config.Config {
	t.Helper()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(text+"token_file = \""+filepath.Join(dir, "token.json")+"\"\n"),
		0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func waitsFor(t *testing.T, clk *clock.Fake, done <-chan error, what string) {
	t.Helper()
	for clk.Waiting() == 0 {
		select {
		case err := <-done:
			t.Fatalf("the daemon went on with no %s: %v", what, err)
		default:
			runtime.Gosched()
		}
	}
}

func TestADaemonWithoutASignInWaitsAndThenReadsTheOwner(t *testing.T) {
	dir := t.TempDir()
	cfg := waitConfig(t, dir, "")
	clk := clock.NewFake(time.Unix(0, 0))
	done := make(chan error, 1)
	go func() { done <- awaitSignIn(t.Context(), cfg, clk, slog.New(slog.DiscardHandler)) }()
	waitsFor(t, clk, done, "a sign-in")
	waitConfig(t, dir, "uid = 1000\ngid = 1001\nmount_in = \"/home/you/fastgd\"\n")
	if err := os.WriteFile(cfg.TokenFile, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	clk.Advance(tokenEvery)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !cfg.HasOwner || cfg.UID != 1000 || cfg.GID != 1001 || cfg.MountIn != "/home/you/fastgd" {
		t.Fatalf("the owner after the sign-in is %v %d:%d in %s", cfg.HasOwner, cfg.UID, cfg.GID, cfg.MountIn)
	}
}

func TestAStopEndsTheWaitForTheSignIn(t *testing.T) {
	cfg := waitConfig(t, t.TempDir(), "")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := awaitSignIn(ctx, cfg, clock.NewFake(time.Unix(0, 0)), slog.New(slog.DiscardHandler))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

func TestASignInWithoutTheOwnerWaitsForIt(t *testing.T) {
	dir := t.TempDir()
	cfg := waitConfig(t, dir, "")
	if err := os.WriteFile(cfg.TokenFile, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewFake(time.Unix(0, 0))
	done := make(chan error, 1)
	go func() { done <- awaitSignIn(t.Context(), cfg, clk, slog.New(slog.DiscardHandler)) }()
	waitsFor(t, clk, done, "the owner")
	waitConfig(t, dir, "uid = 1000\ngid = 1001\n")
	clk.Advance(tokenEvery)
	if err := <-done; err != nil || cfg.UID != 1000 || cfg.GID != 1001 {
		t.Fatalf("got %v, the owner %d:%d", err, cfg.UID, cfg.GID)
	}
}

func TestAConfigOfNoFileWithoutTheOwnerStartsNothing(t *testing.T) {
	cfg := &config.Config{TokenFile: filepath.Join(t.TempDir(), "token.json")}
	if err := os.WriteFile(cfg.TokenFile, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := awaitSignIn(t.Context(), cfg, clock.NewFake(time.Unix(0, 0)),
		slog.New(slog.DiscardHandler)); !errors.Is(err, ErrNoOwner) {
		t.Fatalf("got %v, want %v", err, ErrNoOwner)
	}
}
