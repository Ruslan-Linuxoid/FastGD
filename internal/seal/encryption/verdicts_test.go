package encryption

import (
	"errors"
	"slices"
	"syscall"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestAMoveIsToldByTheMarksAboveIt(t *testing.T) {
	t.Parallel()
	p := policyOver(t, dir("vault", "root", true), dir("in", "vault", false), dir("plain", "root", false),
		dir("holder", "plain", false), dir("inner", "holder", true), dir("other", "root", true))
	file := func(parent string) stored.Item { return stored.Item{ID: "f", Parent: parent} }
	for name, c := range map[string]struct {
		src     stored.Item
		to      string
		crosses bool
		inside  string
	}{
		"a file within a mark":                  {file("vault"), "in", false, ""},
		"a file out of a mark":                  {file("in"), "plain", true, ""},
		"a file into a mark":                    {file("plain"), "vault", true, ""},
		"a file from a mark into another":       {file("vault"), "other", true, ""},
		"a file outside the marks":              {file("plain"), "holder", false, ""},
		"a folder marked to seal, out":          {dir("inner", "holder", true), "root", false, ""},
		"a folder marked to seal, into another": {dir("inner", "holder", true), "vault", false, ""},
		"a folder with a marked one inside":     {dir("holder", "plain", false), "vault", true, "inner"},
		"the same folder outside the marks":     {dir("holder", "plain", false), "root", false, ""},
		"a plain folder into a mark":            {dir("in", "vault", false), "plain", true, ""},
	} {
		want := syscall.Errno(0)
		switch {
		case c.inside != "":
			want = syscall.EACCES
		case c.crosses:
			want = syscall.EXDEV
		}
		if refusal, inside := p.RefusedMove(c.src, c.to); refusal != want || inside != c.inside {
			t.Errorf("%s: the move is refused with %v and %q inside, want %v and %q", name, error(refusal), inside,
				error(want), c.inside)
		}
	}
}

func TestAFileWithoutAHeadStaysToPurge(t *testing.T) {
	t.Parallel()
	p := policyOver(t)
	drive := &writing{revs: []string{"open-1", "seal"}, asked: true}
	p.PurgeLater("f", "seal")
	p.Purge(t.Context(), drive)
	if left := lines(p.store, statekeys.SealPurge); !slices.Equal(left, []string{"f seal"}) || len(drive.deleted) != 0 {
		t.Errorf("the files to purge are %q and the revisions deleted %q, want the file kept and none deleted", left,
			drive.deleted)
	}
}

func TestAFailedCountIsNotAFolderThatHoldsFiles(t *testing.T) {
	t.Parallel()
	failed := errors.New("the database is gone")
	if err := emptyToSeal(0, failed); !errors.Is(err, failed) || errors.Is(err, errSealNotEmpty) {
		t.Errorf("a count that failed gave %v", err)
	}
	if err := emptyToSeal(1, nil); !errors.Is(err, errSealNotEmpty) {
		t.Errorf("a folder with an open file gave %v", err)
	}
	if err := emptyToSeal(0, nil); err != nil {
		t.Errorf("a folder with no open file gave %v", err)
	}
}

func TestAFileIsResealedAsItsPlaceAsks(t *testing.T) {
	t.Parallel()
	p := policyOver(t, dir("marked", "root", true), dir("plain", "root", false), dir("opening", "root", false))
	if err := p.store.SetState(statekeys.SealSwitch, "opening"); err != nil {
		t.Fatal(err)
	}
	file := func(parent string, sealed int64) stored.Item {
		return stored.Item{ID: "f", Parent: parent, Kind: drivekinds.KindFile, RExists: true, SealSize: sealed}
	}
	local := file("marked", 0)
	local.Dirty = true
	denied := file("marked", 0)
	denied.Denied = drivekinds.DenyModify
	for name, c := range map[string]struct {
		it   stored.Item
		want Resealing
	}{
		"sealed below a mark":       {file("marked", 9), ResealKeep},
		"open outside the marks":    {file("plain", 0), ResealKeep},
		"open below a mark":         {file("marked", 0), ResealSend},
		"sealed outside the marks":  {file("plain", 9), ResealKeep},
		"sealed below an unseal":    {file("opening", 9), ResealSend},
		"a version on its way":      {local, ResealWaits},
		"one the user may not edit": {denied, ResealKeep},
		"a folder":                  {dir("sub", "marked", false), ResealKeep},
	} {
		if got := p.Resealing(c.it); got != c.want {
			t.Errorf("%s: the verdict is %d, want %d", name, got, c.want)
		}
	}
	for name, c := range map[string]struct {
		it           stored.Item
		seal, unseal bool
	}{"below a mark": {file("marked", 0), true, false}, "open outside": {file("plain", 0), false, false},
		"sealed outside": {file("plain", 9), false, true}} {
		if seal, unseal, err := p.Sends(c.it); err != nil || seal != c.seal || unseal != c.unseal {
			t.Errorf("%s: the file is sent sealed %v, unsealed %v, %v; want %v, %v", name, seal, unseal, err, c.seal, c.unseal)
		}
	}
}
