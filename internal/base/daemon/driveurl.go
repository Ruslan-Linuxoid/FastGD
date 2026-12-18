package daemon

import (
	"os"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
)

func releaseDriveURL(cfg *config.Config) string {
	if cfg.ClientIDFile != os.DevNull {
		return ""
	}
	return os.Getenv(driveURLEnv)
}
