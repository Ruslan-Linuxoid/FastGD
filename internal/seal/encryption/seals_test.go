package encryption

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func sealOne(t *testing.T, content []byte) (*Seals, *Key, string) {
	t.Helper()
	p := keyed(t, policyOver(t))
	key, _ := p.Key()
	open := md5.Sum(content)
	sum, err := p.Kept.Seal(key, "file-id", 1, bytes.NewReader(content))
	if err != nil || sum != hex.EncodeToString(open[:]) {
		t.Fatalf("the seal tells the md5 %q of its open content, %v", sum, err)
	}
	fd, size, err := p.Kept.Open("file-id", 1)
	if err != nil {
		t.Fatal(err)
	}
	defer fd.Close()
	sealed, err := io.ReadAll(fd)
	if err != nil || int64(len(sealed)) != size || bytes.Contains(sealed, content) {
		t.Fatalf("the seal holds %d bytes of %d, the content open in it: %v, %v", len(sealed), size,
			bytes.Contains(sealed, content), err)
	}
	kept := md5.Sum(sealed)
	return p.Kept, key, hex.EncodeToString(kept[:])
}

func TestASealIsKeptUntilItsUploadIsRecorded(t *testing.T) {
	t.Parallel()
	seals, _, kept := sealOne(t, []byte("the open content"))
	if got := seals.Kept("file-id", 1); got != kept {
		t.Errorf("the seal kept is told by the md5 %q, want that of its file", got)
	}
	seals.Sent("file-id", 1)
	if left, _ := filepath.Glob(filepath.Join(seals.dir, "*")); len(left) != 0 {
		t.Errorf("after the upload is recorded the seals keep %q", left)
	}
}

func TestASealOfAGenerationIsMadeOnce(t *testing.T) {
	t.Parallel()
	content := []byte("the open content")
	seals, key, kept := sealOne(t, content)
	open := md5.Sum(content)
	again, err := seals.Seal(key, "file-id", 1, strings.NewReader("never read"))
	if err != nil || again != hex.EncodeToString(open[:]) || seals.Kept("file-id", 1) != kept {
		t.Errorf("a second sealing of the generation gave %q, %v, and another seal", again, err)
	}
	if _, err := seals.Seal(key, "file-id", 2, bytes.NewReader(content)); err != nil {
		t.Fatal(err)
	}
	if seals.Kept("file-id", 1) != "" || seals.Kept("file-id", 2) == "" {
		t.Error("the seal of the generation before stays beside the new one")
	}
}

func TestASealLeavesTheTracesOfUploads(t *testing.T) {
	t.Parallel()
	seals, key, _ := sealOne(t, []byte("the open content"))
	if err := seals.Trace("file-id", Trace{Gen: 1, Size: 3, MD5: "m", Open: 3}); err != nil {
		t.Fatal(err)
	}
	if _, err := seals.Seal(key, "file-id-2", 5, strings.NewReader("other")); err != nil {
		t.Fatal(err)
	}
	if _, err := seals.Seal(key, "file-id", 2, strings.NewReader("next")); err != nil {
		t.Fatal(err)
	}
	if got, ok := seals.Traced("file-id"); !ok || got.Gen != 1 {
		t.Errorf("after a seal of another generation the trace is %+v, %v; want that of the generation 1", got, ok)
	}
	if seals.Kept("file-id-2", 5) == "" {
		t.Error("a seal of another file whose id starts with this one went")
	}
}

func TestStaleSealsGoAtAStart(t *testing.T) {
	t.Parallel()
	changed := stored.Item{ID: "changed-here", Parent: "root", Name: "a", Kind: drivekinds.KindFile}
	clean := stored.Item{ID: "clean", Parent: "root", Name: "b", Kind: drivekinds.KindFile}
	p := keyed(t, policyOver(t, changed, clean))
	if it, err := p.store.ByID(changed.ID); err != nil {
		t.Fatal(err)
	} else if err := p.store.InTx("mark dirty", func(tx database.Tx) error {
		_, err := tx.Exec(`UPDATE items SET dirty = 1, base = 0, base_tail = 0 WHERE ino = ?`, it.Ino)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	key, _ := p.Key()
	seals := p.Kept
	for _, id := range []string{"changed-here", "clean", "gone"} {
		if _, err := seals.Seal(key, id, 1, strings.NewReader(id)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(seals.dir, "nameless"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	seals.DropStale(p.store)
	if seals.Kept("changed-here", 1) == "" || seals.Kept("clean", 1) != "" || seals.Kept("gone", 1) != "" {
		t.Error("the seals kept after a start are not those of the files changed here alone")
	}
	if _, err := os.Stat(filepath.Join(seals.dir, "nameless")); err == nil {
		t.Error("a file that is no seal of a generation stays")
	}
}
