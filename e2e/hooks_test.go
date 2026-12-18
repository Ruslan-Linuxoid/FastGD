//go:build e2e

package e2e

import (
	"os"
	"slices"
	"strings"
)

const hooksSkip = "needs the hooks of tests, which a release reads none of: "

func (d *daemon) skipWithoutHooks() {
	pause := slices.ContainsFunc(d.env, func(e string) bool { return strings.HasPrefix(e, "FASTGD_PAUSE_AT=") })
	if (d.dieAfter == "" && !pause) || os.Getenv("FASTGD_HOOKS") != "" {
		return
	}
	if os.Getenv("FASTGD_E2E_RELEASE") == "" {
		d.t.Fatalf("the daemon under test reads no hooks of tests outside the e2e of a release: %s", daemonBin(d.t))
	}
	d.t.Skip(hooksSkip + strings.Split(d.t.Name(), "/")[0])
}
