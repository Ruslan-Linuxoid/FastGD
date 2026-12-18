package upload

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/filetree"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/conflicts"
)

func openRows(t *testing.T) (*database.Store, Rows) {
	t.Helper()
	s, err := database.Open(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.SetState(statekeys.RootID, "root"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTop("root", time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	return s, NewRows(s)
}

func made(t *testing.T, s *database.Store, kind drivekinds.Kind, parent, name string) stored.Item {
	t.Helper()
	mime := "text/plain"
	if kind == drivekinds.KindDir {
		mime = "application/vnd.google-apps.folder"
	}
	it, err := filetree.Create(s.Visible(), stored.Item{Kind: kind, Mime: mime, Name: name, Parent: parent})
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func heldInDrive(t *testing.T, s *database.Store, id, name string) stored.Item {
	t.Helper()
	err := s.PutItems([]stored.Item{{ID: id, Kind: drivekinds.KindFile, Mime: "text/plain", Name: name, Parent: "root"}})
	if err != nil {
		t.Fatal(err)
	}
	it, err := s.ByID(id)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func ready(t *testing.T, r Rows, at time.Time) map[stored.Ino]Op {
	t.Helper()
	ops, err := r.readyOps(at, 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	out := map[stored.Ino]Op{}
	for _, op := range ops {
		out[op.Ino] = op
	}
	return out
}

func opsOf(t *testing.T, r Rows, ino stored.Ino) []Op {
	t.Helper()
	ops, err := r.Ops(ino)
	if err != nil {
		t.Fatal(err)
	}
	return ops
}

func TestOperationWaitsForItsFolderAndNoOther(t *testing.T) {
	t.Parallel()
	s, r := openRows(t)
	now := time.Unix(100, 0)
	dir := made(t, s, drivekinds.KindDir, "root", "new")
	in := made(t, s, drivekinds.KindFile, dir.ID, "in.txt")
	deep := made(t, s, drivekinds.KindDir, dir.ID, "deep")
	apart := made(t, s, drivekinds.KindFile, "root", "apart.txt")
	got := ready(t, r, now)

	if _, ok := got[dir.Ino]; !ok || len(got) != 2 || got[apart.Ino].ID == 0 || apart.RExists || dir.RExists {
		t.Fatalf("ready are %+v, want the folder and the file apart from it", got)
	}
	requireFailedFolderHoldsWhatLiesInIt(t, r, got[dir.Ino], dir, apart, now)
	requireCreatedFolderLetsThemGo(t, r, dir, in, deep, now)
}

func requireFailedFolderHoldsWhatLiesInIt(t *testing.T, r Rows, op Op, dir, apart stored.Item, now time.Time) {
	t.Helper()
	if err := r.startOp(op.ID); err != nil {
		t.Fatal(err)
	}
	if err := r.failOp(op, 1, now.Add(time.Minute), "503", failed); err != nil {
		t.Fatal(err)
	}
	if got := ready(t, r, now); len(got) != 1 || got[apart.Ino].ID == 0 {
		t.Fatalf("with the folder's creation failed, ready are %+v", got)
	}
	after, err := r.successors(opsOf(t, r, dir.Ino)[0].ID)
	if err != nil || len(after) != 2 {
		t.Fatalf("the folder's creation has %d successors, %v, want what lies in it", len(after), err)
	}
}

func requireCreatedFolderLetsThemGo(t *testing.T, r Rows, dir, in, deep stored.Item, now time.Time) {
	t.Helper()
	again := ready(t, r, now.Add(time.Hour))[dir.Ino]
	if again.Attempts != 1 || again.LastError != "503" {
		t.Fatalf("the failed operation comes back as %+v", again)
	}
	if err := r.s.Local().MarkCreated(dir.Ino, stored.Remote{}, stored.Sent{Name: "new", Parent: "root"}); err != nil {
		t.Fatal(err)
	}
	if err := r.doneOp(again); err != nil {
		t.Fatal(err)
	}
	got := ready(t, r, now.Add(time.Hour))
	if _, ok := got[in.Ino]; !ok || got[deep.Ino].ID == 0 || deep.RExists || len(opsOf(t, r, dir.Ino)) != 0 {
		t.Fatalf("with the folder created, ready are %+v", got)
	}
}

func TestChangeDuringSendingQueuesAnOperationAfterIt(t *testing.T) {
	t.Parallel()
	s, r := openRows(t)
	now := time.Unix(100, 0)
	it := heldInDrive(t, s, "f1", "a.txt")
	if err := s.InTx("mark dirty", func(tx database.Tx) error {
		_, err := tx.Exec(`UPDATE items SET dirty = 1, base = 0, base_tail = 0 WHERE ino = ?`, it.Ino)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	sending, ok := ready(t, r, now)[it.Ino]
	if !ok {
		t.Fatal("a first write queued no operation")
	}
	requireRenameDuringUploadQueuesAfterIt(t, s, r, it, sending, now)

	if err := r.RequeueSending(); err != nil {
		t.Fatal(err)
	}
	ops := opsOf(t, r, it.Ino)
	if got, err := s.ByIno(it.Ino); err != nil || len(ops) != 1 || ops[0].State != stored.OpQueued ||
		got.Name != "b.txt" || !got.Dirty || ops[0].ID != sending.ID {
		t.Fatalf("after a kill the item %+v has %+v, want the earlier operation for the write and the rename: %v", got, ops,
			err)
	}
}

func requireRenameDuringUploadQueuesAfterIt(
	t *testing.T, s *database.Store, r Rows, it stored.Item, sending Op, now time.Time,
) {
	t.Helper()
	if err := r.startOp(sending.ID); err != nil {
		t.Fatal(err)
	}
	if err := conflicts.Rename(s.Visible(), it, filetree.Key("root"), "b.txt", nil); err != nil {
		t.Fatal(err)
	}
	ops := opsOf(t, r, it.Ino)
	if len(ops) != 2 || ops[0].State != stored.OpSending || ops[1].State != stored.OpQueued {
		t.Fatalf("a rename during the upload left %+v", ops)
	}
	if got := ready(t, r, now); len(got) != 0 {
		t.Fatalf("the operation after the one being sent is ready: %+v", got)
	}
}

func TestRefusalsCountWhileTheItemAsksForTheSame(t *testing.T) {
	t.Parallel()
	s, r := openRows(t)
	it := heldInDrive(t, s, "f1", "a.txt")
	if err := conflicts.Rename(s.Visible(), it, filetree.Key("root"), "b.txt", nil); err != nil {
		t.Fatal(err)
	}
	if a, b := refuseTheOp(t, r, it, true), refuseTheOp(t, r, it, true); a != 1 || b != 2 {
		t.Fatalf("two refusals in a row count %d and %d", a, b)
	}
	renamed, err := s.ByIno(it.Ino)
	if err != nil {
		t.Fatal(err)
	}
	if err := conflicts.Rename(s.Visible(), renamed, filetree.Key("root"), "c.txt", nil); err != nil {
		t.Fatal(err)
	}
	if got := refuseTheOp(t, r, it, true); got != 1 {
		t.Fatalf("a refusal after another name was given counts %d, want 1", got)
	}
	if a, b := refuseTheOp(t, r, it, true), refuseTheOp(t, r, it, false); a != 2 || b != 0 {
		t.Fatalf("a refusal and a failure of another kind count %d and %d, want 2 and 0", a, b)
	}
	if got := refuseTheOp(t, r, it, true); got != 1 {
		t.Fatalf("a refusal after a failure of another kind counts %d, want 1", got)
	}
}

func refuseTheOp(t *testing.T, r Rows, it stored.Item, refused bool) int {
	t.Helper()
	op := opsOf(t, r, it.Ino)[0]
	if err := r.startOp(op.ID); err != nil {
		t.Fatal(err)
	}
	why := failed
	if refused {
		why = failedRefused
	}
	if err := r.failOp(op, op.Attempts+1, time.Unix(0, 0), "no", why); err != nil {
		t.Fatal(err)
	}
	return opsOf(t, r, it.Ino)[0].Refused
}

func TestALateSessionOfACleanFileIsNotRecorded(t *testing.T) {
	t.Parallel()
	s, r := openRows(t)
	it := heldInDrive(t, s, "f1", "a.txt")
	if err := r.setUploadSession(it.Ino, stored.Session{Address: "https://upload/late"}); err != nil {
		t.Fatal(err)
	}
	if ses, err := s.Local().UploadSession(it.Ino); err != nil || ses.Address != "" {
		t.Fatalf("a clean file has the session %q: %v", ses.Address, err)
	}
}
