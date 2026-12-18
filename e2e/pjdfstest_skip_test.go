//go:build e2e

package e2e

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type pjdfstestSkipped struct {
	all    bool
	checks []int

	maybe []int
}

func (s *pjdfstestSkipped) against(name string, bad []int) []string {
	if s.all {
		if len(bad) == 0 {
			return []string{name + " *: the list skips it, and it passes"}
		}
		return nil
	}
	var wrong []string
	for _, n := range bad {
		if !slices.Contains(s.checks, n) && !slices.Contains(s.maybe, n) {
			wrong = append(wrong, fmt.Sprintf("%s %d: fails", name, n))
		}
	}
	for _, n := range s.checks {
		if !slices.Contains(bad, n) {
			wrong = append(wrong, fmt.Sprintf("%s %d: the list skips it, and it passes", name, n))
		}
	}
	return wrong
}

var maybeReason = regexp.MustCompile(`^\s*(finding [0-9]+|owner decision Q[0-9]+): `)

func readPjdfstestSkip(t *testing.T, list string) map[string]pjdfstestSkipped {
	t.Helper()
	out := map[string]pjdfstestSkipped{}
	for i, line := range strings.Split(list, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		what, why, ok := strings.Cut(line, " -- ")
		fields := strings.Fields(what)
		if !ok || strings.TrimSpace(why) == "" || len(fields) != 2 {
			t.Fatalf("pjdfstest_skip.txt:%d: not FILE CHECKS -- REASON: %q", i+1, line)
		}
		s := out[fields[0]]
		if fields[1] == "*" {
			s.all = true
		} else if err := s.add(fields[1], why); err != nil {
			t.Fatalf("pjdfstest_skip.txt:%d: %v", i+1, err)
		}
		out[fields[0]] = s
	}
	return out
}

func (s *pjdfstestSkipped) add(checks, why string) error {
	for n := range strings.SplitSeq(checks, ",") {
		num, maybe := strings.CutPrefix(n, "?")
		k, err := strconv.Atoi(num)
		if err != nil {
			return err
		}
		switch {
		case !maybe:
			s.checks = append(s.checks, k)
		case maybeReason.MatchString(why):
			s.maybe = append(s.maybe, k)
		default:
			return fmt.Errorf("?%d with no open finding or decision of the owner as the reason", k)
		}
	}
	return nil
}

func TestTheListTakesAMaybeOnlyOfAFindingOrADecisionOfTheOwner(t *testing.T) {
	for why, ok := range map[string]bool{
		"finding 619: a rename":                   true,
		"owner decision Q529: a folder keeps":     true,
		"owner decision pending: dir nlink":       false,
		"Drive has no symbolic links: symlink(2)": false,
	} {
		var s pjdfstestSkipped
		if err := s.add("3,?7", why); (err == nil) != ok {
			t.Errorf("?7 of %q: %v", why, err)
		}
	}
}
