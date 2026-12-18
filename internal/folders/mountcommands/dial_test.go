package mountcommands

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestASocketNotOursIsToldApart(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root opens any socket")
	}
	path := filepath.Join(t.TempDir(), "control.sock")
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	_, err = ask(path, "list", 0)
	if err == nil || !strings.Contains(err.Error(), "is not yours") || strings.Contains(err.Error(), "not running") {
		t.Fatalf("a socket not ours gives %v", err)
	}
}
