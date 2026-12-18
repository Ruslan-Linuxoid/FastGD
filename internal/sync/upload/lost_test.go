package upload_test

import (
	"bytes"
	"path"
	"regexp"
	"strings"
)

const lostDir = "/Lost and Found (FastGD)/My Drive"

const noteSuffix = " (note).txt"

func (s *stand) names(dir string) []string {
	s.t.Helper()
	d, err := s.at(dir)
	if err != nil {
		return nil
	}
	entries, err := s.store.Children(d.ID)
	if err != nil {
		s.t.Fatal(err)
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Display)
	}
	return out
}

func (s *stand) hasLost() bool {
	_, err := s.at(lostDir)
	return err == nil
}

func (s *stand) requireNoLost() {
	s.t.Helper()
	if s.hasLost() {
		s.t.Fatalf("Lost and Found is there, holding %q", s.names(lostDir))
	}
}

func (s *stand) requireShelved(dir, stem, ext string, want []byte) {
	s.t.Helper()
	at := path.Join(lostDir, dir)
	var files []string
	for _, n := range s.names(at) {
		if !strings.HasSuffix(n, noteSuffix) {
			files = append(files, n)
		}
	}
	conflict := regexp.MustCompile(`^` + regexp.QuoteMeta(stem) + ` \(conflict \d{4}-\d{2}-\d{2} ` +
		`\d{2}-\d{2}-\d{2}\)` + regexp.QuoteMeta(ext) + `$`)
	if len(files) != 1 || !conflict.MatchString(files[0]) {
		s.t.Fatalf("%s holds %q, want one conflict of %s%s", at, files, stem, ext)
	}
	note := string(s.read(path.Join(at, files[0]+noteSuffix)))
	if !strings.Contains(note, "File: "+files[0]+"\n") || !strings.Contains(note, "Reason: ") {
		s.t.Fatalf("the note of %s says %q", files[0], note)
	}
	if !bytes.Equal(s.read(path.Join(at, files[0])), want) {
		s.t.Fatalf("%s does not hold the local version", files[0])
	}
}
