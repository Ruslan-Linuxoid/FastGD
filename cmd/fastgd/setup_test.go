package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
)

func TestTheOwnerIsWhoRanFastgd(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	homes := func(name string) (string, error) {
		if name != "you" {
			return "", errors.New("no such user")
		}
		return "/home/you", nil
	}
	got, err := caller(1000, 1000, 1001, env(map[string]string{"HOME": "/home/me"}), homes)
	if err != nil || got != (user{uid: 1000, gid: 1001, home: "/home/me"}) {
		t.Fatalf("a user: %+v, %v", got, err)
	}
	sudo := env(map[string]string{"SUDO_UID": "1000", "SUDO_GID": "1001", "SUDO_USER": "you", "HOME": "/root"})
	got, err = caller(0, 0, 0, sudo, homes)
	if err != nil || got != (user{uid: 1000, gid: 1001, name: "you", home: "/home/you"}) {
		t.Fatalf("under sudo: %+v, %v", got, err)
	}
	for name, e := range map[string]func(string) string{
		"root":         env(nil),
		"sudo of root": env(map[string]string{"SUDO_UID": "0", "SUDO_GID": "0", "SUDO_USER": "root"}),
	} {
		if _, err := caller(0, 0, 0, e, homes); !errors.Is(err, errRootWithoutSudo) {
			t.Errorf("%s: got %v, want %v", name, err, errRootWithoutSudo)
		}
	}
	if _, err := caller(1000, 1000, 1001, env(nil), homes); err == nil {
		t.Error("a user with no home named a mount_in")
	}
	nobody := env(map[string]string{"SUDO_UID": "1000", "SUDO_GID": "1001", "SUDO_USER": "nobody"})
	if _, err := caller(0, 0, 0, nobody, homes); err == nil {
		t.Error("a user sudo names with no home named a mount_in")
	}
}

func TestTheMountFolderIsReadOffMountinfo(t *testing.T) {
	for in, want := range map[string]string{
		`/home/u/fastgd/you\040me`: "/home/u/fastgd/you me",
		`/mnt/a\134b`:              `/mnt/a\b`,
		`/mnt/end\04`:              `/mnt/end\04`,
	} {
		if got := unescapeMount(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
	if mountedAt("/proc", false) != "/proc" || mountedAt("/pro", true) != "/proc" {
		t.Error("/proc is not found mounted")
	}
	if mountedAt("/pro", false) != "" {
		t.Error("a path found by its start without prefix")
	}
}

func TestFastgdShowsOnlyTheStatusOfAServiceWithItsSignInAndOwner(t *testing.T) {
	yes := func() bool { return true }
	no := func() bool { return false }
	owned, unowned := &config.Config{HasOwner: true}, &config.Config{}
	for name, c := range map[string]struct {
		token    string
		cfg      *config.Config
		signedIn func() bool
		want     bool
	}{
		"signed in, with the owner": {"", owned, yes, true},
		"without the owner":         {"", unowned, yes, false},
		"not signed in":             {"", owned, no, false},
		"with -token":               {"token.json", owned, yes, false},
	} {
		if got := statusOnly(c.token, c.cfg, c.signedIn); got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}

func TestTheMountIsFoundThroughALinkInMountIn(t *testing.T) {
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink("/", link); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out strings.Builder
	if err := awaitMount(ctx, &config.Config{MountIn: link}, "proc@example.com", &out); err != nil ||
		out.String() != "Drive is at /proc\n" {
		t.Fatalf("awaitMount through a link: %v\n%s", err, out.String())
	}
}

func TestAMountInMountInIsFoundThroughALink(t *testing.T) {
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink("/sys", link); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out strings.Builder
	if err := awaitMount(ctx, &config.Config{MountIn: link}, "", &out); err != nil ||
		!strings.HasPrefix(out.String(), "Drive is at /sys/") {
		t.Fatalf("awaitMount through a link: %v\n%s", err, out.String())
	}
}

func TestACopyOfTheSignInIsWholeAndTheUsersAlone(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "from.json"), filepath.Join(dir, "token.json")
	if err := os.WriteFile(src, []byte(`{"refresh_token":"r"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(src, dst); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(dst); err != nil || string(got) != `{"refresh_token":"r"}` {
		t.Fatalf("the copy is %q, %v", got, err)
	}
	if fi, err := os.Stat(dst); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("the copy is %v, %v; want 0600", fi, err)
	}
	if in, err := os.ReadDir(dir); err != nil || len(in) != 2 {
		t.Fatalf("the folder holds %v, %v; want the file and its copy", in, err)
	}
}
