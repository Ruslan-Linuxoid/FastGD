package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestABuildWithoutTheKeyOfTheAppNamesClientIDFile(t *testing.T) {
	dir := t.TempDir()
	if err := authCmd([]string{"-token", filepath.Join(dir, "token.json")}); !errors.Is(err, errNoKeyForAuth) ||
		!strings.Contains(err.Error(), "-client-id") || strings.Contains(err.Error(), "config") {
		t.Errorf("auth without a key of the app gives %v, want it to name -client-id and no config", err)
	}
}

func TestAuthTakesTheClientOfItsFlag(t *testing.T) {
	dir := t.TempDir()
	web := filepath.Join(dir, "web.json")
	if err := os.WriteFile(web, []byte(`{"web":{"client_id":"w"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := authCmd([]string{"-client-id", web, "-token", filepath.Join(dir, "token.json")})
	if err == nil || !strings.Contains(err.Error(), web) || !strings.Contains(err.Error(), "Web application") {
		t.Errorf("auth with -client-id of a Web client gives %v, want the refusal of that file", err)
	}
}
