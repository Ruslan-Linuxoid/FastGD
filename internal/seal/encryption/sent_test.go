package encryption

import (
	"testing"
)

func TestTracesGoUpToTheGenerationSent(t *testing.T) {
	t.Parallel()
	s := newSeals(t.TempDir())
	for gen := int64(1); gen <= 3; gen++ {
		if err := s.Trace("f", Trace{Gen: gen, Size: gen, MD5: "m", Open: gen, OpenMD5: "o"}); err != nil {
			t.Fatal(err)
		}
	}
	if got, ok := s.Traced("f"); !ok || got.Gen != 3 {
		t.Fatalf("Traced tells %+v, %v; want the trace of generation 3", got, ok)
	}
	s.Sent("f", 2)
	if got, ok := s.Traced("f"); !ok || got.Gen != 3 || len(s.traces("f")) != 1 {
		t.Fatalf("after Sent of 2, the traces are %+v; want that of 3 alone", s.traces("f"))
	}
	s.Sent("f", 3)
	if got, ok := s.Traced("f"); ok {
		t.Fatalf("after Sent of 3, Traced tells %+v", got)
	}
}
