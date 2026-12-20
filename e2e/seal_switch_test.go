//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
)

func TestAFolderOfFilesIsSealedAndOpened(t *testing.T) {
	e := startEmu(t)
	vault := e.Mkdir(e.Root(), "Vault")
	a := e.WriteFile(vault, "a.txt", []byte("a one"))
	e.Update(a, func(f *driveemulator.File) { f.Content = []byte("a two") })
	e.WriteFile(e.Mkdir(vault, "sub"), "b.txt", []byte("the content of b"))
	theirs := e.Put(driveemulator.File{Name: "theirs.txt", Parents: []string{vault}, Content: []byte("theirs"),
		OwnedByOther: true})
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	place := places(t, d) + "/vault"
	d.mustMount("add", "My Drive/Vault", place)
	if out := d.mustMount("seal", place); !strings.Contains(out, "sealed") {
		t.Fatalf("mount seal answered %q", out)
	}
	requireContent(t, d.path("Vault/a.txt"), "a two")
	if err := os.WriteFile(d.path("Vault/new.txt"), []byte("the new content"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitSealed(t, e, key, []byte("a two"), "Vault", "a.txt")
	waitSealed(t, e, key, []byte("the content of b"), "Vault", "sub", "b.txt")
	waitSealed(t, e, key, []byte("the new content"), "Vault", "new.txt")
	waitOneRevision(t, e, "Vault", "a.txt")
	waitSealed(t, e, key, []byte("theirs"), "Vault", "theirs.txt")
	waitOneRevision(t, e, "Vault", "theirs.txt")
	if f, ok := e.ByPath("Vault", "theirs.txt"); !ok || f.ID != theirs {
		t.Fatal("theirs.txt is another file of Drive once sealed")
	}
	if f, ok := e.ByPath("Vault", "a.txt"); !ok || f.ID != a {
		t.Fatal("a.txt is another file of Drive once sealed")
	}

	d.mustMount("unseal", place)
	waitOpen(t, e, []byte("a two"), "Vault", "a.txt")
	waitOpen(t, e, []byte("the content of b"), "Vault", "sub", "b.txt")
	waitOneRevision(t, e, "Vault", "a.txt")
	waitOpen(t, e, []byte("theirs"), "Vault", "theirs.txt")
	waitOneRevision(t, e, "Vault", "theirs.txt")
	requireContent(t, d.path("Vault/new.txt"), "the new content")
}

func TestASealOfAFolderGoesOnAfterACrash(t *testing.T) {
	e := startEmu(t)
	vault := e.Mkdir(e.Root(), "Vault")
	e.WriteFile(vault, "a.txt", []byte("the content of a"))
	e.WriteFile(vault, "b.txt", []byte("the content of b"))
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	place := places(t, d) + "/vault"
	d.mustMount("add", "My Drive/Vault", place)

	e.SetUploadPace(time.Minute, 0)
	d.mustMount("seal", place)
	fast.Sleep(onFast(time.Second))
	d.kill()
	e.SetUploadPace(0, 0)
	d.start()
	waitSealed(t, e, key, []byte("the content of a"), "Vault", "a.txt")
	waitSealed(t, e, key, []byte("the content of b"), "Vault", "b.txt")
}

func TestASealCutShortInItsWalkGoesOn(t *testing.T) {
	e := startEmu(t)
	vault := e.Mkdir(e.Root(), "Vault")
	e.WriteFile(vault, "a.txt", []byte("the content of a"))
	d := newDaemon(t, e)
	key := sealKey(t, d)
	d.start()
	place := places(t, d) + "/vault"
	d.mustMount("add", "My Drive/Vault", place)

	e.Update(vault, func(f *driveemulator.File) { f.AppProperties = map[string]string{"fastgdSealFolder": "1"} })
	waitFor(t, "the mark of the folder read from Drive", func() bool {
		return strings.Contains(d.mustMount("list"), "sealed")
	})
	d.stop()
	const set = `INSERT INTO state(key, value) VALUES ('%s', '%s')
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`
	d.inDB(fmt.Sprintf(set, statekeys.SealSwitch.String(), vault))
	d.start()
	waitSealed(t, e, key, []byte("the content of a"), "Vault", "a.txt")
}

func TestAFolderOpenedWhileItsSealGoesEndsOpen(t *testing.T) {
	e := startEmu(t)
	vault := e.Mkdir(e.Root(), "Vault")
	e.WriteFile(vault, "a.txt", []byte("the content of a"))
	d := newDaemon(t, e)
	sealKey(t, d)
	d.start()
	place := places(t, d) + "/vault"
	d.mustMount("add", "My Drive/Vault", place)

	e.SetUploadPace(3*time.Second, 0)
	d.mustMount("seal", place)
	fast.Sleep(onFast(time.Second))
	d.mustMount("unseal", place)
	e.SetUploadPace(0, 0)
	waitOpen(t, e, []byte("the content of a"), "Vault", "a.txt")
}
