package testenv

import (
	"os"
	"regexp"
	"testing"
)

func TestTheModuleIsThatOfGoMod(t *testing.T) {
	mod, err := os.ReadFile("../../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^module (\S+)$`).FindSubmatch(mod)
	if m == nil || modulePath() != string(m[1])+"/" {
		t.Fatalf("the module is %q; go.mod names %q", modulePath(), m)
	}
}
