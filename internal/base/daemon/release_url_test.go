package daemon

import (
	"os"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
)

func TestAReleaseTakesTheAddressOfDriveOnlyWithoutAClient(t *testing.T) {
	t.Setenv(driveURLEnv, "http://127.0.0.1:1")
	if got := releaseDriveURL(&config.Config{ClientIDFile: "/etc/fastgd/client_id.json"}); got != "" {
		t.Errorf("a release with a client of Google talks to %q", got)
	}
	if got := releaseDriveURL(&config.Config{}); got != "" {
		t.Errorf("a release with the key of the app talks to %q", got)
	}
	if got := releaseDriveURL(&config.Config{ClientIDFile: os.DevNull}); got != "http://127.0.0.1:1" {
		t.Errorf("a release without a client talks to %q", got)
	}
}
