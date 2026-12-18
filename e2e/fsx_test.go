//go:build e2e

package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"strconv"
	"testing"
)

const fsxOpsEnv = "FASTGD_FSX_OPS"

const fsxOps = 3000

func TestFsxOnAFileOfTheMountReadsWhatItWrote(t *testing.T) {
	ops := fsxOps
	if v := os.Getenv(fsxOpsEnv); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			t.Fatalf("%s=%q: %v", fsxOpsEnv, v, err)
		}
		ops = n
	}
	e := startEmu(t)
	d := newDaemon(t, e)
	d.start()
	name := d.path("fsx.bin")
	cmd := exec.CommandContext(t.Context(), "fsx", "-q", "-N", strconv.Itoa(ops), "-S", "579", "-P", t.TempDir(), name)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fsx: %v\n%s", err, out)
	}
	t.Logf("fsx, %d operations:\n%s", ops, out)
	waitFor(t, "Drive to hold the file as the mount reads it", func() bool {
		want, err := os.ReadFile(name)
		f, ok := e.ByPath("fsx.bin")
		return err == nil && ok && bytes.Equal(f.Content, want)
	})
}
