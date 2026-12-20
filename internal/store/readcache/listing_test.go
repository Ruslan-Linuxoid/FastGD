package readcache

import (
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestAListingReadBeforeAWriteAnswersNothingAsItLands(t *testing.T) {
	t.Parallel()
	l := Listing{Writes: &Writes{}}
	at, _ := l.Now()
	dir := stored.Item{ID: "d", Ino: 2}
	l.Keep(at, &dir, []stored.Entry{{Item: stored.Item{ID: "a", Ino: 3}, Display: "a.txt"}})
	if _, _, known := l.Child("d", "a.txt"); !known {
		t.Fatal("scenario not built: the listing of d is not kept")
	}
	var known bool
	if err := l.Writes.Around(func() error {
		_, _, known = l.Child("d", "a.txt")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if known {
		t.Error("the listing read before a write answered as the write landed")
	}
}
