package encryption

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

func policyOver(t *testing.T, items ...stored.Item) *Policy {
	t.Helper()
	store, err := database.Open(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.PutItems(items); err != nil {
		t.Fatal(err)
	}
	return mustPolicy(t)(NewPolicy(store, Access{KeyErr: ErrNoKey}, actionqueue.New(), t.TempDir(), "",
		slog.New(slog.DiscardHandler)))
}

func keyed(t *testing.T, p *Policy) *Policy {
	t.Helper()
	path := filepath.Join(t.TempDir(), "seal.key")
	if err := Generate(path); err != nil {
		t.Fatal(err)
	}
	key, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return mustPolicy(t)(NewPolicy(p.store, Access{Key: key}, actionqueue.New(), t.TempDir(), "", p.log))
}

func dir(id, parent string, marked bool) stored.Item {
	return stored.Item{ID: id, Parent: parent, Name: id, Kind: drivekinds.KindDir, SealedFolder: marked}
}

type writing struct {
	revs    []string
	head    string
	asked   bool
	deleted []string
	marks   map[string]bool
}

func (d *writing) Get(context.Context, string) (*driveapi.File, error) {
	head := d.head
	d.between()
	return &driveapi.File{HeadRevision: head}, nil
}

func (d *writing) Revisions(context.Context, string) ([]string, error) {
	revs := slices.Clone(d.revs)
	d.between()
	return revs, nil
}

func (d *writing) DeleteRevision(_ context.Context, _, rev string) error {
	d.deleted = append(d.deleted, rev)
	return nil
}

func (d *writing) UpdateMeta(_ context.Context, id string, u driveapi.MetaUpdate) (*driveapi.File, error) {
	if d.marks == nil {
		d.marks = map[string]bool{}
	}
	d.marks[id] = *u.SealFolder
	return &driveapi.File{ID: id, SealedFolder: *u.SealFolder}, nil
}

func (d *writing) between() {
	if d.asked {
		return
	}
	d.asked = true
	d.revs, d.head = append(d.revs, "written"), "written"
}

func TestAPurgeDeletesNoRevisionWrittenWhileItGoes(t *testing.T) {
	t.Parallel()
	p := policyOver(t)
	drive := &writing{revs: []string{"open-1", "seal", "open-2"}, head: "seal"}
	p.PurgeLater("f", "seal")
	p.Purge(t.Context(), drive)
	if want := []string{"open-1", "open-2"}; !slices.Equal(drive.deleted, want) {
		t.Errorf("the purge deleted the revisions %q, want %q", drive.deleted, want)
	}
	if left := lines(p.store, statekeys.SealPurge); len(left) != 0 {
		t.Errorf("the file purged stays to purge: %q", left)
	}
}

func TestOneRuleTellsWhatIsSealed(t *testing.T) {
	t.Parallel()
	theirs := dir("theirs", "marked", false)
	theirs.NotMine = true
	p := policyOver(t, dir("marked", "root", true), dir("sub", "marked", false), theirs, dir("plain", "root", false))
	if got := p.Marked(); !slices.Equal(got, []string{"marked"}) {
		t.Fatalf("the folders marked to seal are %q", got)
	}
	for parent, want := range map[string]bool{"marked": true, "sub": true, "theirs": false, "plain": false} {
		if got := p.SealedBy(stored.Item{Parent: parent}) != ""; got != want {
			t.Errorf("an item in %s is sealed: %v, want %v", parent, got, want)
		}
	}
	if p.SealedBy(stored.Item{Parent: "sub", Shared: true}) != "" {
		t.Error("an item of Shared with me below a mark is sealed")
	}
}

func TestTheMarkAndTheKeyTellWhatIsWritten(t *testing.T) {
	t.Parallel()
	p := policyOver(t, dir("marked", "root", true), dir("sub", "marked", false), dir("plain", "root", false))
	open, sealed := stored.Item{Parent: "sub"}, stored.Item{Parent: "sub", SealSize: 9}
	outside := stored.Item{Parent: "plain", SealSize: 9}
	for name, c := range map[string]struct {
		got, want string
	}{
		"a write over an open file below a mark, without the key":  {p.RefusedWrite(open), "marked"},
		"a write over a sealed file below a mark, without the key": {p.RefusedWrite(sealed), "marked"},
		"a new item below a mark, without the key":                 {p.RefusedCreate("sub"), "marked"},
		"a new item outside the marks, without the key":            {p.RefusedCreate("plain"), ""},
		"a write over a file sealed outside the marks, no key":     {p.RefusedWrite(outside), "plain"},
		"a write below a mark, with the key":                       {keyed(t, p).RefusedWrite(sealed), ""},
		"a new item below a mark, with the key":                    {keyed(t, p).RefusedCreate("sub"), ""},
		"a write over a file sealed outside the marks, with a key": {keyed(t, p).RefusedWrite(outside), "plain"},
	} {
		if c.got != c.want {
			t.Errorf("%s is refused for %q, want %q", name, c.got, c.want)
		}
	}
}

func TestAMarkIsSetInDrive(t *testing.T) {
	t.Parallel()
	p := keyed(t, policyOver(t, dir("root", "", false), dir("vault", "root", false), dir("sub", "vault", false)))
	if err := p.store.SetState(statekeys.RootID, "root"); err != nil {
		t.Fatal(err)
	}
	drive := &writing{}
	if err := p.Mark(t.Context(), drive, "vault"); err != nil || !drive.marks["vault"] ||
		!slices.Equal(p.Marked(), []string{"vault"}) {
		t.Fatalf("a mark gave %v, Drive holds %v and the policy %q", err, drive.marks, p.Marked())
	}
	if err := p.unmark(t.Context(), drive, "sub"); !errors.Is(err, errSealedAbove) {
		t.Errorf("the unseal of a folder below a mark gave %v", err)
	}
	if err := p.unmark(t.Context(), drive, "vault"); err != nil || drive.marks["vault"] || len(p.Marked()) != 0 {
		t.Errorf("the mark taken off gave %v, Drive holds %v and the policy %q", err, drive.marks, p.Marked())
	}
}

func TestAPolicyWithoutAKeyOrOnItsOwnAppMarksNothing(t *testing.T) {
	t.Parallel()
	p := policyOver(t, dir("vault", "root", false))
	p = mustPolicy(t)(NewPolicy(p.store, Access{}, actionqueue.New(), t.TempDir(), "", p.log))
	if key, err := p.Key(); key != nil || !errors.Is(err, ErrNoKey) {
		t.Errorf("a policy without a key gives the key %v, %v", key, err)
	}
	drive := &writing{}
	if err := p.Mark(t.Context(), drive, "vault"); !errors.Is(err, errSealNoKey) || !errors.Is(err, ErrNoKey) {
		t.Errorf("a mark without the key gave %v", err)
	}
	own := keyed(t, p)
	own.ownApp = true
	for name, err := range map[string]error{"mark": own.Mark(t.Context(), drive, "vault"),
		"unmark": own.unmark(t.Context(), drive, "vault"), "switch": own.Switch(t.Context(), drive, "vault", true)} {
		if !errors.Is(err, errOwnApp) {
			t.Errorf("a %s on an app key of one's own gave %v", name, err)
		}
	}
	if len(drive.marks) != 0 {
		t.Errorf("Drive was asked for the marks %v", drive.marks)
	}
}

func TestThePolicyWaitsForTheTreeToBeRead(t *testing.T) {
	t.Parallel()
	p := policyOver(t)
	p = mustPolicy(t)(NewPolicy(p.store, Access{}, actionqueue.New(), t.TempDir(), "now", p.log))
	if p.Ready() {
		t.Error("a policy over a tree not read is ready")
	}
	if err := p.store.SetState(statekeys.Fields, "now"); err != nil {
		t.Fatal(err)
	}
	if p.Ready() {
		t.Error("a policy before its first poll is ready")
	}
	p.Polled()
	if !p.Ready() {
		t.Error("a policy over a tree read with its fields is not ready")
	}
	p.PollFailed()
	if p.Ready() {
		t.Error("a policy after a failed poll is ready")
	}
}

func mustPolicy(t *testing.T) func(*Policy, error) *Policy {
	t.Helper()
	return func(p *Policy, err error) *Policy {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
}

func TestAPolicyWithNoQueueIsRefused(t *testing.T) {
	t.Parallel()
	p := policyOver(t)
	if _, err := NewPolicy(p.store, Access{}, nil, t.TempDir(), "", p.log); err == nil {
		t.Fatal("a policy with no queue was made")
	}
}

func TestAPolicyOverAClosedDatabaseIsRefused(t *testing.T) {
	t.Parallel()
	p := policyOver(t)
	if err := p.store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := NewPolicy(p.store, Access{}, actionqueue.New(), t.TempDir(), "", p.log); err == nil {
		t.Fatal("a policy over a closed database was made")
	}
}
