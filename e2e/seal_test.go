//go:build e2e

package e2e

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

func sealKey(t *testing.T, d *daemon) string {
	t.Helper()
	out, err := rootCmd(t.Context(), daemonBin(t), "seal-key", "--config",
		filepath.Join(d.dir, "config.toml")).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "keep a copy") {
		t.Fatalf("seal-key: %v\n%s", err, out)
	}
	return filepath.Join(d.dir, "seal.key")
}

func opened(t *testing.T, key string, sealed []byte) []byte {
	t.Helper()
	cmd := rootCmd(t.Context(), "age", "-d", "-i", key)
	cmd.Stdin = bytes.NewReader(sealed)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("age -d: %v", err)
	}
	return out
}

func waitSealed(t *testing.T, e *emu, key string, want []byte, path ...string) {
	t.Helper()
	waitFor(t, strings.Join(path, "/")+" sealed in Drive", func() bool {
		f, ok := e.ByPath(path...)
		if !ok || f.AppProperties["fastgdSeal"] != "age" {
			return false
		}
		for name, v := range f.AppProperties {
			if strings.Contains(v, openMD5(want)) {
				t.Fatalf("Drive holds the md5 of the open content in %s", name)
			}
		}
		got, _ := e.Get(f.ID)
		return !bytes.Contains(got.Content, want[:min(len(want), 16)]) && bytes.Equal(opened(t, key, got.Content), want)
	})
}

func openMD5(content []byte) string {
	sum := md5.Sum(content)
	return hex.EncodeToString(sum[:])
}

func waitOpen(t *testing.T, e *emu, want []byte, path ...string) {
	t.Helper()
	waitFor(t, strings.Join(path, "/")+" open in Drive", func() bool {
		f, ok := e.ByPath(path...)
		if !ok || f.AppProperties["fastgdSeal"] != "" {
			return false
		}
		got, _ := e.Get(f.ID)
		return bytes.Equal(got.Content, want)
	})
}

func TestASealedFolderSealsWhatIsWritten(t *testing.T) {
	e := startEmu(t)
	e.Mkdir(e.Root(), "Vault")
	e.Mkdir(e.Root(), "Plain")
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	at := places(t, d)
	if out := d.mustMount("add", "--seal", "My Drive/Vault", at+"/vault"); strings.TrimSpace(out) != "bound" {
		t.Fatalf("mount add --seal answered %q", out)
	}
	if out := d.mustMount("list"); !strings.Contains(out, "stream, sealed") {
		t.Fatalf("mount list shows %q", out)
	}
	secret := []byte("the secret of the vault")
	if err := os.WriteFile(filepath.Join(at, "vault", "a.txt"), secret, 0o644); err != nil {
		t.Fatal(err)
	}
	waitSealed(t, e, key, secret, "Vault", "a.txt")
	if fi, err := os.Stat(d.path("Vault/a.txt")); err != nil || fi.Size() != int64(len(secret)) {
		t.Fatalf("the mount shows the size %v, %v; want %d", fi, err, len(secret))
	}
	requireContent(t, d.path("Vault/a.txt"), string(secret))

	more := append(append([]byte{}, secret...), " and more"...)
	if err := os.WriteFile(d.path("Vault/a.txt"), more, 0o644); err != nil {
		t.Fatalf("a write into a sealed file in the cache: %v", err)
	}
	secret = more
	waitSealed(t, e, key, secret, "Vault", "a.txt")
	if err := os.Rename(d.path("Vault/a.txt"), d.path("Plain/a.txt")); !errors.Is(err, syscall.EXDEV) {
		t.Fatalf("a move out of the sealed folder: %v, want EXDEV", err)
	}
	copyAcross(t, d.path("Vault/a.txt"), d.path("Plain/a.txt"))
	waitOpen(t, e, secret, "Plain", "a.txt")
	if err := os.Rename(d.path("Plain/a.txt"), d.path("Vault/b.txt")); !errors.Is(err, syscall.EXDEV) {
		t.Fatalf("a move into the sealed folder: %v, want EXDEV", err)
	}
	copyAcross(t, d.path("Plain/a.txt"), d.path("Vault/b.txt"))
	waitSealed(t, e, key, secret, "Vault", "b.txt")
}

func copyAcross(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(from); err != nil {
		t.Fatal(err)
	}
}

func moveInDrive(t *testing.T, e *emu, id string, path ...string) {
	t.Helper()
	dir, ok := e.ByPath(path...)
	if !ok {
		t.Fatalf("Drive holds no %s", strings.Join(path, "/"))
	}
	e.Update(id, func(f *driveemulator.File) { f.Parents = []string{dir.ID} })
}

func TestASealedFileReadsFromTheMiddle(t *testing.T) {
	e := startEmu(t)
	e.Mkdir(e.Root(), "Vault")
	e.WriteFile(e.Root(), "open.txt", []byte("open"))
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	d.mustMount("add", "--seal", "My Drive/Vault", places(t, d)+"/vault")
	big := testenv.RandomBytes(3<<20+777, 251)
	if err := os.WriteFile(d.path("Vault/big.bin"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	waitSealed(t, e, key, big, "Vault", "big.bin")
	d.stop()

	other := newDaemon(t, e)
	copyKey(t, key, other)
	other.start()
	if fi, err := os.Stat(other.path("Vault/big.bin")); err != nil || fi.Size() != int64(len(big)) {
		t.Fatalf("a daemon that read the tree from Drive shows the size %v, %v; want %d, the open size", fi, err,
			len(big))
	}
	f, err := os.Open(other.path("Vault/big.bin"))
	if err != nil {
		t.Fatal(err)
	}
	part := make([]byte, 5000)
	_, err = f.ReadAt(part, 2<<20+123)
	f.Close()
	if err != nil || !bytes.Equal(part, big[2<<20+123:2<<20+5123]) {
		t.Fatalf("a read from the middle of the sealed file: %v", err)
	}
	other.stop()

	asService(t, "the cache is the service's, and a cache with its list alone is one a new database starts from", func() {
		dropAllBut(t, d.cache, "mounts.json")
	})
	d.start()
	w, err := os.OpenFile(d.path("Vault/big.bin"), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.WriteAt([]byte("written"), 1000)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatal(err)
	}
	copy(big[1000:], "written")
	waitSealed(t, e, key, big, "Vault", "big.bin")
	d.stop()

	requireKeyless(t, e)
}

func dropAllBut(t *testing.T, dir, keep string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, en := range entries {
		if en.Name() == keep {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, en.Name())); err != nil {
			t.Fatal(err)
		}
	}
}

func copyKey(t *testing.T, key string, d *daemon) {
	t.Helper()
	asRoot(t, "the key of sealed files is root's alone, as the package keeps it beside its config", func() {
		data, err := os.ReadFile(key)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d.dir, "seal.key"), data, 0o600); err != nil {
			t.Fatal(err)
		}
	})
}

func requireKeyless(t *testing.T, e *emu) {
	t.Helper()
	keyless := newDaemon(t, e)
	keyless.start()
	if _, err := os.ReadFile(keyless.path("Vault/big.bin")); !errors.Is(err, syscall.EIO) {
		t.Fatalf("a sealed file without the key reads with %v, want EIO", err)
	}
	requireContent(t, keyless.path("open.txt"), "open")
	out, _ := rootCmd(t.Context(), daemonBin(t), "status", "--config",
		filepath.Join(keyless.dir, "config.toml")).CombinedOutput()
	if !strings.Contains(string(out), "the key of sealed files is not there") || !strings.Contains(string(out),
		"Vault/big.bin") {
		t.Fatalf("status without the key tells\n%s", out)
	}
}

func TestAFolderOfAnotherUserIsNotSealed(t *testing.T) {
	e := startEmu(t)
	e.Put(driveemulator.File{Name: "Theirs", MimeType: driveemulator.MimeFolder, SharedWithMe: true})
	full := e.Mkdir(e.Root(), "Full")
	e.WriteFile(full, "a.txt", []byte("a"))
	d := newDaemon(t, e)
	sealKey(t, d)
	d.start()
	at := places(t, d)
	for folder, why := range map[string]string{"Shared with me/Theirs": "another user", "My Drive/Full": "empty"} {
		out, err := d.mountCmd("add", "--seal", folder, at+"/"+filepath.Base(folder))
		if err == nil || !strings.Contains(out, why) {
			t.Errorf("mount add --seal %s: %v, %q; want a refusal: %s", folder, err, out, why)
		}
	}
	if out := d.mustMount("list"); strings.Contains(out, "sealed") {
		t.Fatalf("a refused folder is listed: %q", out)
	}
}
