package encryption

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/durable"
)

type Trace struct {
	Gen, Size int64
	MD5       string

	Open    int64
	OpenMD5 string
}

func (s *Seals) Trace(id string, t Trace) error {
	if s == nil {
		return nil
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	path := s.path(id, t.Gen) + ".sent"
	line := fmt.Sprintf("%d %s %d %s\n", t.Size, t.MD5, t.Open, cmp.Or(t.OpenMD5, "-"))
	return durable.WriteFile(path, []byte(line))
}

func (s *Seals) Traced(id string) (Trace, bool) {
	out := s.traces(id)
	if len(out) == 0 {
		return Trace{}, false
	}
	return slices.MaxFunc(out, func(a, b Trace) int { return cmp.Compare(a.Gen, b.Gen) }), true
}

func (s *Seals) traces(id string) []Trace {
	names, err := filepath.Glob(filepath.Join(s.dir, id+"-*.sent"))
	if err != nil {
		return nil
	}
	var out []Trace
	for _, name := range names {
		genText := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(name), id+"-"), ".sent")
		gen, err := strconv.ParseInt(genText, 10, 64)
		if err != nil {
			continue
		}

		b, err := os.ReadFile(name)
		if err != nil {
			continue
		}
		t := Trace{Gen: gen}
		if _, err := fmt.Sscan(string(b), &t.Size, &t.MD5, &t.Open, &t.OpenMD5); err != nil {
			continue
		}
		if t.OpenMD5 == "-" {
			t.OpenMD5 = ""
		}
		out = append(out, t)
	}
	return out
}
