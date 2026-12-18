package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func rootOps(t *testing.T) []string {
	t.Helper()
	var ops []string
	for _, m := range regexp.MustCompile(`sudo fastgd mount ([a-z|]+)`).FindAllStringSubmatch(mountUsage, -1) {
		for op := range strings.SplitSeq(m[1], "|") {
			if !slices.Contains(ops, op) {
				ops = append(ops, op)
			}
		}
	}
	if len(ops) == 0 {
		t.Fatal("the usage of mount names no command with sudo")
	}
	return ops
}

func TestEveryCommandOfRootIsNamedSo(t *testing.T) {
	page, err := os.ReadFile("../../site/setup.html")
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range rootOps(t) {
		if !strings.Contains(string(page), "<code>mount "+op+"</code>") {
			t.Errorf("the page of the set-up does not name mount %s among the commands of root", op)
		}
		if !strings.Contains(string(readme), "`mount "+op+"`") {
			t.Errorf("the README does not name mount %s among the commands of root", op)
		}
		if !strings.Contains(errNotRoot.Error(), op) {
			t.Errorf("the refusal of a user other than root does not name mount %s", op)
		}
	}
}
