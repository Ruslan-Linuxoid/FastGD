package localedits

import (
	"bytes"
	"context"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (k kept) sent(t *testing.T, ino stored.Ino) []byte {
	t.Helper()
	k.FillBases(t.Context())
	it := k.item(t, ino)
	size, _, _ := k.Keeper.Seen(ino)
	content, err := os.ReadFile(k.clean.Path(it.ID))
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(content)) < size {
		t.Fatalf("the sparse file has %d of the %d bytes of the file", len(content), size)
	}
	return content[:size]
}

func randomDrive(size int, seed uint64) *inDrive {
	d := &inDrive{id: "id-a", content: make([]byte, size)}
	rng := rand.New(rand.NewPCG(seed, seed))
	for i := range d.content {
		d.content[i] = byte(rng.Uint32())
	}
	return d
}

func TestTruncateOfAnUploadedFileReachesDrive(t *testing.T) {
	k := open(t)
	it := k.created(t, "id-f", "f.txt", []byte("long content"))
	if err := k.Persist(it); err != nil {
		t.Fatal(err)
	}
	if out := k.uploaded(t, k.item(t, it.Ino)); out != outCleaned {
		t.Fatalf("scenario not built: the upload ended as %v", out)
	}
	if err := k.Changes.Truncate(context.Background(), k.item(t, it.Ino), 4); err != nil {
		t.Fatal(err)
	}
	if !k.item(t, it.Ino).Dirty {
		t.Fatal("the cut did not mark the uploaded file dirty")
	}
	if got := k.sent(t, it.Ino); string(got) != "long" {
		t.Fatalf("an upload sends %q", got)
	}
}

type step struct {
	data []byte
	off  int64
	size int64
}

func TestTruncationMatchesExt4AndReachesDrive(t *testing.T) {
	for name, steps := range map[string][]step{

		"cut then write": {{size: 70000}, {data: []byte("into the cut page"), off: 69990}, {size: 200000},
			{data: []byte("past the cut"), off: 150000}},

		"cut then grow": {{size: 5000}, {size: 9000}},

		"grow then write": {{size: 400000}, {data: []byte("in the grown part"), off: 350000}},
	} {
		t.Run(name, func(t *testing.T) {
			requireTruncationMatchesExt4(t, steps)
		})
	}
}

func requireTruncationMatchesExt4(t *testing.T, steps []step) {
	t.Helper()
	d := randomDrive(300<<10, 96)
	k := openOver(t, t.TempDir(), d, d.stream, nil)
	it := k.fromDrive(t, d)

	ref := filepath.Join(t.TempDir(), "ref")
	if err := os.WriteFile(ref, d.content, 0o600); err != nil {
		t.Fatal(err)
	}
	rf, err := os.OpenFile(ref, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer rf.Close()
	k.Changes.AddWriter(it)
	applySteps(t, k, it.Ino, rf, steps)
	k.Changes.CloseWriter(it.Ino)
	want, err := os.ReadFile(ref)
	if err != nil {
		t.Fatal(err)
	}
	if got := k.whole(t, it.Ino); !bytes.Equal(got, want) {
		t.Fatal("the file reads different from the same steps on the local file system")
	}
	if got := k.sent(t, it.Ino); !bytes.Equal(got, want) {
		t.Fatal("an upload sends other bytes than the file")
	}
}

func TestWriteOverAMissingTailKeepsTheWrite(t *testing.T) {

	d := randomDrive(10000, 110)
	k := openOver(t, t.TempDir(), d, d.stream, nil)
	it := k.fromDrive(t, d)
	if err := k.Changes.MakeDirty(it, false, nil, time.Time{}); err != nil {
		t.Fatal(err)
	}
	k.Changes.AddWriter(k.item(t, it.Ino))
	patch := bytes.Repeat([]byte("p"), 3808)
	if err := k.Changes.Write(context.Background(), k.item(t, it.Ino), 8192, patch); err != nil {
		t.Fatal(err)
	}
	if downloads, _ := d.counts(); downloads != 0 {
		t.Fatalf("the write over the tail downloaded %d times", downloads)
	}
	want := append(bytes.Clone(d.content[:8192]), patch...)
	k.Changes.CloseWriter(it.Ino)
	if got := k.whole(t, it.Ino); !bytes.Equal(got, want) {
		t.Fatal("the file reads the Drive version over the write")
	}
	if got := k.sent(t, it.Ino); !bytes.Equal(got, want) {
		t.Fatal("an upload sends other bytes than the written file")
	}
}

func applySteps(t *testing.T, k kept, ino stored.Ino, rf *os.File, steps []step) {
	t.Helper()
	for _, s := range steps {
		if s.data != nil {
			if err := k.Changes.Write(context.Background(), k.item(t, ino), s.off, s.data); err != nil {
				t.Fatal(err)
			}
			if _, err := rf.WriteAt(s.data, s.off); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := k.Changes.Truncate(context.Background(), k.item(t, ino), s.size); err != nil {
			t.Fatal(err)
		}
		if err := rf.Truncate(s.size); err != nil {
			t.Fatal(err)
		}
	}
}
