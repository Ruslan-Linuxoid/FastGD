package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
)

func handOverSetup(t *testing.T, email string) (cfgPath, state, from string) {
	t.Helper()
	state, user := t.TempDir(), t.TempDir()
	cfgPath = filepath.Join(state, "config.toml")
	text := "# mount_in = \"/mnt/fastgd\"\ntoken_file = \"" + filepath.Join(state, "token.json") + "\"\n"
	if err := os.WriteFile(cfgPath, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	from = filepath.Join(user, "token.json")
	if err := os.WriteFile(from, []byte(`{"refresh_token":"r"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if email != "" {
		if err := os.WriteFile(EmailFile(from), []byte(email+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return cfgPath, state, from
}

func TestTheSignInGoesToTheServiceWithTheOwner(t *testing.T) {
	cfgPath, state, from := handOverSetup(t, "you@example.com")
	uid, gid := uint32(os.Getuid()), uint32(os.Getgid())
	cfg, err := TakeSignIn(cfgPath, from, Owner{UID: uid, GID: gid, Home: "/home/you"})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.HasOwner || cfg.UID != uid || cfg.GID != gid {
		t.Fatalf("the owner is %v %d:%d", cfg.HasOwner, cfg.UID, cfg.GID)
	}
	requireMountIn(t, cfgPath, cfg, "/home/you/fastgd")
	requireKept(t, cfgPath)
	for _, f := range []string{"token.json", "token.email"} {
		fi, err := os.Stat(filepath.Join(state, f))
		if err != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("%s: %v, %v; want 0600", f, fi, err)
		}
	}
	if EmailOf(filepath.Join(state, "token.json")) != "you@example.com" {
		t.Fatal("the email did not go with the sign-in")
	}
	requireWhole(t, state)
}

func requireWhole(t *testing.T, state string) {
	t.Helper()
	if got, err := os.ReadFile(filepath.Join(state, "token.json")); err != nil || string(got) != `{"refresh_token":"r"}` {
		t.Fatalf("the token file is %q, %v", got, err)
	}
	if left, _ := filepath.Glob(filepath.Join(state, "*.new*")); len(left) > 0 {
		t.Fatalf("files left beside: %v", left)
	}
}

func requireMountIn(t *testing.T, cfgPath string, cfg *config.Config, want string) {
	t.Helper()
	if again, err := config.Load(cfgPath); err != nil || again.MountIn != want || cfg.MountIn != want {
		t.Fatalf("mount_in is %q, in the file %+v, %v; want %s", cfg.MountIn, again, err, want)
	}
}

func requireKept(t *testing.T, cfgPath string) {
	t.Helper()
	text, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), "# mount_in = \"/mnt/fastgd\"\n") {
		t.Fatalf("the config lost its own lines:\n%s", text)
	}
	if fi, err := os.Stat(cfgPath); err != nil || fi.Mode().Perm() != 0o644 {
		t.Fatalf("the config is %v, %v; want 0644", fi, err)
	}
}

func TestASignInAgainKeepsTheOwnerAndDropsAnEmailOfBefore(t *testing.T) {
	cfgPath, state, from := handOverSetup(t, "you@example.com")
	uid, gid := uint32(os.Getuid()), uint32(os.Getgid())
	if _, err := TakeSignIn(cfgPath, from, Owner{UID: uid, GID: gid, Home: "/home/you"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(EmailFile(from)); err != nil {
		t.Fatal(err)
	}
	cfg, err := TakeSignIn(cfgPath, from, Owner{UID: uid + 1, GID: gid + 1, Home: "/home/other"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UID != uid || cfg.GID != gid || cfg.MountIn != "/home/you/fastgd" {
		t.Fatalf("the owner became %d:%d in %s", cfg.UID, cfg.GID, cfg.MountIn)
	}
	if _, err := os.Stat(filepath.Join(state, "token.email")); !os.IsNotExist(err) {
		t.Fatalf("the email of before is left: %v", err)
	}
}

func TestASignInKeepsTheMountInOfTheConfig(t *testing.T) {
	cfgPath, _, from := handOverSetup(t, "")
	text, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, append(text, "mount_in = \"/srv/drive\"\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := TakeSignIn(cfgPath, from, Owner{UID: 1000, GID: 1000, Home: "/home/you"})
	if err != nil || !cfg.HasOwner {
		t.Fatalf("the sign-in gave %+v, %v", cfg, err)
	}
	requireMountIn(t, cfgPath, cfg, "/srv/drive")
}
