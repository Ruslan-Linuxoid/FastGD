//go:build e2e && realdrive

package e2e

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
)

func TestRealSealedFolder(t *testing.T) {
	needsCarriedKey(t)
	r := testenv.RealDrive(t)
	d := newRealDaemon(t, r, startProxy(t))
	key := sealKey(t, d)
	vault := r.MakeFolder("Vault", r.Folder)
	d.start()
	d.mustMount("add", "--seal", "My Drive/"+r.FolderName+"/Vault", places(t, d)+"/vault")
	secret := []byte("the secret of the real vault")
	if err := os.WriteFile(inFolder(d, r, "Vault/a.txt"), secret, 0o644); err != nil {
		t.Fatal(err)
	}
	var id string
	waitFor(t, "the sealed file in Drive", func() bool {
		var list struct {
			Files []struct {
				ID            string            `json:"id"`
				AppProperties map[string]string `json:"appProperties"`
			} `json:"files"`
		}
		q := url.Values{"q": {"'" + vault + "' in parents and name = 'a.txt' and trashed = false"},
			"fields": {"files(id,appProperties)"}}
		if code, _ := r.GetJSON("files", q, &list); code != http.StatusOK || len(list.Files) != 1 ||
			list.Files[0].AppProperties["fastgdSeal"] != "age" {
			time.Sleep(3 * time.Second)
			return false
		}
		id = list.Files[0].ID
		return true
	})
	raw, code, err := media(t, r, id)
	if err != nil || code != http.StatusOK || bytes.Contains(raw, secret) ||
		!bytes.Equal(opened(t, key, raw), secret) {
		t.Fatalf("Drive gives the file as %d bytes, %v; want the seal of the secret", len(raw), err)
	}
	requireContent(t, inFolder(d, r, "Vault/a.txt"), string(secret))
}

func media(t *testing.T, r *testenv.Real, id string) ([]byte, int, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		"https://www.googleapis.com/drive/v3/files/"+id+"?alt=media", nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := r.HTTP.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	return raw, resp.StatusCode, err
}

func TestRealSealedOverKeepsNoOpenRevision(t *testing.T) {
	needsCarriedKey(t)
	r := testenv.RealDrive(t)
	d := newRealDaemon(t, r, startProxy(t))
	sealKey(t, d)
	vault := r.MakeFolder("Vault", r.Folder)
	d.start()
	d.mustMount("add", "--seal", "My Drive/"+r.FolderName+"/Vault", places(t, d)+"/vault")
	writeIn(t, d, r, "kept.txt", []byte("the plain secret, one"))
	inDrive(t, r, "kept.txt", sum([]byte("the plain secret, one")))
	writeIn(t, d, r, "kept.txt", []byte("the plain secret, two"))
	inDrive(t, r, "kept.txt", sum([]byte("the plain secret, two")))
	id := fileIn(t, r, "kept.txt")
	revs, err := r.Drive.Revisions(t.Context(), id)
	if err != nil || len(revs) < 2 {
		t.Fatalf("the file has the revisions %v, %v; want two", revs, err)
	}
	if err := r.Drive.KeepRevision(t.Context(), id, revs[0], true); err != nil {
		t.Fatal(err)
	}

	if _, err := r.Drive.UpdateMeta(t.Context(), id, driveapi.MetaUpdate{OldParent: r.Folder,
		NewParent: vault}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the file sealed with one revision", func() bool {
		revs, err := r.Drive.Revisions(t.Context(), id)
		f, ferr := r.Drive.Get(t.Context(), id)
		return err == nil && ferr == nil && len(revs) == 1 && f.Seal != nil && len(f.Parents) == 1 &&
			f.Parents[0] == vault
	})
}

func fileIn(t *testing.T, r *testenv.Real, name string) string {
	t.Helper()
	var list struct{ Files []struct{ ID string } }
	q := url.Values{"q": {"'" + r.Folder + "' in parents and name = '" + name + "' and trashed = false"},
		"fields": {"files(id)"}}
	if code, body := r.GetJSON("files", q, &list); code != http.StatusOK || len(list.Files) != 1 {
		t.Fatalf("files.list answered %d: %s", code, body)
	}
	return list.Files[0].ID
}
