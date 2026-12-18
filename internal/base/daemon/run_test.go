package daemon

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/signin"
)

func TestADaemonWithoutATokenSaysToRunAuth(t *testing.T) {
	t.Setenv(driveURLEnv, "")
	dir := t.TempDir()
	cfg := &config.Config{ClientIDFile: filepath.Join(dir, "client_id.json"), TokenFile: filepath.Join(dir, "token.json")}
	client := `{"installed":{"client_id":"id","auth_uri":"http://127.0.0.1:1/a","token_uri":"http://127.0.0.1:1/t"}}`
	if err := os.WriteFile(cfg.ClientIDFile, []byte(client), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg.TokenFile, []byte(`{"access_token":"a"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := driveClient(t.Context(), cfg, slog.New(slog.DiscardHandler)); !errors.Is(err, signin.ErrNoToken) {
		t.Fatalf("the start without a refresh token ends with %v", err)
	}
}

func TestARunWithoutTheKeyOfTheAppNamesClientIDFile(t *testing.T) {
	t.Setenv(driveURLEnv, "")
	cfg := &config.Config{TokenFile: filepath.Join(t.TempDir(), "token.json")}
	if _, err := driveClient(t.Context(), cfg, slog.New(slog.DiscardHandler)); !errors.Is(err, signin.ErrNoAppClient) {
		t.Errorf("run without a key of the app gives %v", err)
	}
}
