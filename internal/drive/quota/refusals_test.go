package quota

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/drivekinds"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func TestRefusalsKeepTheLatestPairs(t *testing.T) {
	t.Parallel()
	r := newRefusals()
	now := time.Unix(0, 0)
	for i := range refusalsKept {
		r.tell(Refusal{ID: strconv.Itoa(i), Right: "canDownload"}, now)
	}
	if tell, _ := r.tell(Refusal{ID: "0", Right: "canDownload"}, now); tell {
		t.Fatal("a repeat of a kept pair takes a line")
	}
	r.tell(Refusal{ID: "new", Right: "canDownload"}, now)
	if tell, _ := r.tell(Refusal{ID: "0", Right: "canDownload"}, now); tell {
		t.Fatal("the pair refused last went, not the one refused longest ago")
	}
	if tell, n := r.tell(Refusal{ID: "1", Right: "canDownload"}, now); !tell || n != 0 {
		t.Fatalf("the pair that went tells %v with %d repeats, want a line with none", tell, n)
	}
	if tell, _ := r.tell(Refusal{ID: "0", Right: "canModifyContent"}, now); !tell {
		t.Fatal("another right on the same item takes no line")
	}
	if tell, _ := r.tell(Refusal{ID: "0", Right: "canDownload", What: "cut"}, now); !tell {
		t.Fatal("the same right asked for another thing takes no line")
	}
}

func TestRefusalsToldAtOnceCountEach(t *testing.T) {
	t.Parallel()
	r := newRefusals()
	now := time.Unix(0, 0)
	key := Refusal{ID: "0", Right: "canModifyContent"}
	r.tell(key, now)
	const programs, each = 8, 1000
	gate := make(chan struct{})
	var all sync.WaitGroup
	for range programs {
		all.Go(func() {
			<-gate
			for range each {
				r.tell(key, now)
			}
		})
	}
	close(gate)
	all.Wait()
	if tell, n := r.tell(key, now.Add(refusalEvery)); !tell || n != programs*each {
		t.Fatalf("after %d refusals told at once the line tells %v, %d", programs*each, tell, n)
	}
}

func repeatsTold(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		if _, after, ok := strings.Cut(l, "repeats="); ok {
			out[i], _, _ = strings.Cut(strings.TrimSpace(after), " ")
		}
	}
	return out
}

func limitedTree(t *testing.T, store *database.Store) (full, deep stored.Item) {
	t.Helper()
	root := stored.Item{ID: "root", Parent: ":mydrive", Kind: drivekinds.KindDir}
	full = stored.Item{ID: "full", Parent: root.ID, Name: "full", Kind: drivekinds.KindDir}
	x := stored.Item{ID: "x", Parent: root.ID, Name: "x", Kind: drivekinds.KindDir}
	deep = stored.Item{ID: "y", Parent: x.ID, Name: "y", Kind: drivekinds.KindDir}
	a := stored.Item{ID: "a", Parent: full.ID, Name: "a", Kind: drivekinds.KindFile}
	if err := store.PutItems([]stored.Item{root, full, x, deep, a}); err != nil {
		t.Fatal(err)
	}
	return full, deep
}

func TestRefusalsByTheLimitsTakeALineInTenMinutes(t *testing.T) {
	t.Parallel()
	s := logged(t, Limits{MaxChildren: 1, MaxDepth: 2})
	full, deep := limitedTree(t, s.store)
	refuse := func() {
		t.Helper()
		for _, in := range []stored.Item{full, deep} {
			if _, err := s.q.RoomIn(in, 1); !errors.Is(err, syscall.ENOSPC) {
				t.Fatalf("a folder past a limit in %s got %v, want ENOSPC", in.ID, err)
			}
		}
	}
	for range 10 {
		refuse()
		s.clock.Advance(60 * time.Millisecond)
	}
	s.clock.Advance(10 * time.Minute)
	refuse()
	for _, msg := range []string{"a Drive folder holds no more items", "Drive keeps folders no deeper"} {
		if got := repeatsTold(s.lines.with(msg)); !slices.Equal(got, []string{"", "9"}) {
			t.Errorf("the lines %q tell the repeats %q, want none, then 9", msg, got)
		}
	}
}

func TestTheLimitsOfOneFolderTakeALineEach(t *testing.T) {
	t.Parallel()
	s := logged(t, Limits{MaxChildren: 1, MaxDepth: 2})
	_, deep := limitedTree(t, s.store)
	if _, err := s.q.RoomIn(deep, 1); !errors.Is(err, syscall.ENOSPC) {
		t.Fatalf("a folder past the depth got %v, want ENOSPC", err)
	}
	b := stored.Item{ID: "b", Parent: deep.ID, Name: "b", Kind: drivekinds.KindFile}
	if err := s.store.PutItems([]stored.Item{b}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.q.RoomIn(deep, 0); !errors.Is(err, syscall.ENOSPC) {
		t.Fatalf("a file in a full folder got %v, want ENOSPC", err)
	}
	for _, msg := range []string{"Drive keeps folders no deeper", "a Drive folder holds no more items"} {
		if n := len(s.lines.with(msg)); n != 1 {
			t.Errorf("the log tells %q %d times, want once", msg, n)
		}
	}
}
