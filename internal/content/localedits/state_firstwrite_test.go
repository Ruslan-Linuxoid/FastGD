package localedits

import (
	"errors"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/content/localedits/editstate"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestFirstWriteGoesInOnlyOverTheVersionItFetched(t *testing.T) {
	d := &inDrive{id: "id-a", content: make([]byte, 3*page())}
	k := openOver(t, t.TempDir(), d, d.stream, nil)
	it := k.fromDrive(t, d)
	same := func(int64) int64 { return it.Size }
	wrote := false
	write := func(*editstate.State, stored.Item) error { wrote = true; return nil }
	other, local := it, it
	other.MD5 = "of the version before the poll"
	local.Dirty = true
	for name, based := range map[string]stored.Item{"another version": other, "taken for one changed here": local} {
		if err := k.Changes.change(based, same, write); !errors.Is(err, errAnotherBase) {
			t.Fatalf("%s: the change ended with %v", name, err)
		}
		if now := k.item(t, it.Ino); now.Dirty || wrote {
			t.Fatalf("%s: the file is changed here %v, written %v", name, now.Dirty, wrote)
		}
	}
	if err := k.Changes.change(it, same, write); err != nil {
		t.Fatal(err)
	}
	if now := k.item(t, it.Ino); !now.Dirty || !wrote {
		t.Fatalf("over the version fetched the file is changed here %v, written %v", now.Dirty, wrote)
	}
}
