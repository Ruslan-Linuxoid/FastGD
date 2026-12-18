package modeswitch

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

func TestAModeIsReadByItsName(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]folderlist.Mode{"stream": folderlist.Stream,
		"download": folderlist.Download, "backup": folderlist.Backup, "mirror": folderlist.Mirror} {
		for _, read := range []func(string) (folderlist.Mode, error){ModeOf, ModeOfNew} {
			if got, err := read(name); err != nil || got != want || got.Name() != name {
				t.Errorf("%s is read as %q: %v", name, got, err)
			}
		}
	}
}

func TestANameThatIsNoModeIsRefused(t *testing.T) {
	t.Parallel()
	if got, err := ModeOfNew(""); err != nil || got != folderlist.Stream {
		t.Errorf("a folder added with no mode is %q: %v", got, err)
	}
	for _, read := range []func(string) (folderlist.Mode, error){ModeOf, ModeOfNew} {
		if _, err := read("torrent"); err == nil || err.Error() != `unknown mode "torrent"` {
			t.Errorf("a name that is no mode gave %v", err)
		}
	}
	if _, err := ModeOf(""); err == nil || err.Error() != `unknown mode ""` {
		t.Errorf("a change to no mode gave %v", err)
	}
}
