package encryption

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveapi"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func file(id, parent string, sealSize int64) stored.Item {
	return stored.Item{ID: id, Parent: parent, Name: id, Kind: drivekinds.KindFile, RExists: true, SealSize: sealSize}
}

func TestAFileWhoseMarksCannotBeReadIsNotSent(t *testing.T) {
	t.Parallel()
	p := keyed(t, policyOver(t, dir("vault", "root", true)))
	if err := p.store.Close(); err != nil {
		t.Fatal(err)
	}
	if seal, unseal, err := p.Sends(file("f", "vault", 0)); err == nil {
		t.Errorf("a file whose marks cannot be read is sent sealed %v, unsealed %v", seal, unseal)
	}
}

func TestAFolderAboveThatCannotBeReadDecidesNothing(t *testing.T) {
	t.Parallel()
	p := policyOver(t, dir("vault", "root", true))
	if err := p.store.Close(); err != nil {
		t.Fatal(err)
	}
	if own, mark, err := ownWalk(p.store, "vault", []string{"vault"}); err == nil {
		t.Errorf("a walk over folders that cannot be read tells own %v below %q", own, mark)
	}
}

type refusing struct{ writing }

func (*refusing) UpdateMeta(context.Context, string, driveapi.MetaUpdate) (*driveapi.File, error) {
	return nil, errors.New("Drive refused")
}

func TestAMarkThatDidNotChangeLeavesNoFolderToSendAnew(t *testing.T) {
	t.Parallel()
	p := keyed(t, policyOver(t, dir("root", "", false), dir("vault", "root", false), dir("sub", "vault", false),
		dir("sealed", "root", true), dir("inner", "sealed", false)))
	if err := p.store.SetState(statekeys.RootID, "root"); err != nil {
		t.Fatal(err)
	}
	if err := p.Switch(t.Context(), &refusing{}, "vault", true); err == nil {
		t.Fatal("a mark Drive refused went through")
	}
	if err := p.Switch(t.Context(), &writing{}, "inner", false); !errors.Is(err, errSealedAbove) {
		t.Fatalf("the undoing of a mark that lies above gave %v", err)
	}
	if got := p.Switching(); len(got) != 0 {
		t.Errorf("the folders whose files go to Drive anew are %q, want none", got)
	}
}

func TestTheFilesSealedOutsideTheMarksAreTheUsersOwn(t *testing.T) {
	t.Parallel()
	shared, others := file("shared", "vault", 9), file("others", "plain", 9)
	shared.Shared, others.NotMine = true, true
	theirs := dir("theirs", "vault", false)
	theirs.NotMine = true
	p := policyOver(t, dir("vault", "root", true), dir("plain", "root", false), theirs,
		file("inside", "vault", 9), file("outside", "plain", 9), file("below theirs", "theirs", 9), shared, others)
	got, err := sealedOutside(p.store.Read())
	if want := []string{"below theirs", "outside"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("the files sealed outside the marks are %q, %v; want %q", got, err, want)
	}
}
