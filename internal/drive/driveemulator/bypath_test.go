package driveemulator

import (
	"bytes"
	"fmt"
	"testing"
)

func TestByPathCopiesTheContentOfWhatItFindsAlone(t *testing.T) {
	e := New()
	many, one := e.Mkdir(e.Root(), "many"), e.Mkdir(e.Root(), "one")
	for i := range 8 {
		e.WriteFile(many, fmt.Sprintf("f%d.bin", i), bytes.Repeat([]byte("x"), 1<<10))
	}
	e.WriteFile(one, "f7.bin", bytes.Repeat([]byte("x"), 1<<10))
	inMany := testing.AllocsPerRun(100, func() { e.ByPath("many", "f7.bin") })
	inOne := testing.AllocsPerRun(100, func() { e.ByPath("one", "f7.bin") })
	if inMany > inOne {
		t.Fatalf("a look up allocates %v times among 8 files and %v times beside none", inMany, inOne)
	}
}
