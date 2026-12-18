//go:build testhooks

package localedits

import (
	"crypto/md5"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/cespare/xxhash/v2"
)

func (k kept) upload(t *testing.T, it stored.Item) (*editstate.State, editstate.Upload) {
	t.Helper()
	st, gen, size, mtime := k.Keeper.Snap(it)
	content, err := os.ReadFile(k.clean.Path(it.ID))
	if err != nil {
		t.Fatal(err)
	}
	sum := fmt.Sprintf("%x", md5.Sum(content[:size]))
	return st, editstate.Upload{
		Item: it, Gen: gen, Size: size, Remote: stored.Remote{MD5: sum, Version: 2, Rev: "r1"}, SentMD5: sum,
		SentHash: xxhash.Sum64(content[:size]), SentMeta: stored.Sent{Name: it.Name, Parent: it.Parent, Mtime: mtime},
	}
}

func (k kept) rewritten(t *testing.T, ino stored.Ino, content string) stored.Item {
	t.Helper()
	if err := k.Changes.Truncate(t.Context(), k.item(t, ino), 0); err != nil {
		t.Fatal(err)
	}
	if err := k.Changes.Write(t.Context(), k.item(t, ino), 0, []byte(content)); err != nil {
		t.Fatal(err)
	}
	return k.item(t, ino)
}

func TestKeepSentKeepsTheContentDriveTookAlone(t *testing.T) {
	t.Parallel()
	k := open(t)
	it := k.created(t, "1abc", "f.bin", []byte("content"))
	if err := k.Recorder.Record(k.upload(t, it)); err != nil {
		t.Fatal(err)
	}
	for _, other := range []string{"CONTENT", "conXent"} {
		if kept, err := k.Recorder.KeepSent(k.rewritten(t, it.Ino, other)); kept || err != nil {
			t.Fatalf("%q, of the size of the content sent, was kept as sent: %v, %v", other, kept, err)
		}
	}
	same := k.rewritten(t, it.Ino, "content")
	if !same.ContentLocal() {
		t.Fatal("scenario not built: the file saved again is clean before KeepSent")
	}
	if kept, err := k.Recorder.KeepSent(same); !kept || err != nil {
		t.Fatalf("the content Drive took was not kept: %v, %v", kept, err)
	}
	if now := k.item(t, it.Ino); now.ContentLocal() {
		t.Error("the file kept as sent still waits for an upload")
	}
}

func TestRecordPendingRecordsTheUploadTheDatabaseMissed(t *testing.T) {
	t.Parallel()
	k := open(t)
	it := k.created(t, "1abc", "f.bin", []byte("content"))
	if now, err := k.Recorder.RecordPending(it); err != nil || now.Dirty != it.Dirty || now.MD5 != it.MD5 {
		t.Fatalf("a file with no upload pending changed: %v", err)
	}
	st, up := k.upload(t, it)
	fail := errors.New("the database is locked")
	k.BeforeRecord(func() error { return fail })
	if err := k.Recorder.Record(st, up); !errors.Is(err, fail) || st.Pending() == nil {
		t.Fatalf("scenario not built: the upload is not pending (%v)", err)
	}
	k.BeforeRecord(nil)
	now, err := k.Recorder.RecordPending(it)
	if err != nil {
		t.Fatal(err)
	}
	if now.ContentLocal() || now.MD5 != up.Remote.MD5 || st.Pending() != nil {
		t.Errorf("the pending upload is not recorded: local %v, md5 %q, pending %v", now.ContentLocal(), now.MD5,
			st.Pending() != nil)
	}
}
