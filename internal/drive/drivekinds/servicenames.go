package drivekinds

import (
	"regexp"
	"strings"
)

var serviceNames = regexp.MustCompile(`^(?:\.~lock\..*#|.*\.swp|.*\.crdownload|(?i:desktop\.ini|thumbs\.db|` +
	`EFS\d+\.tmp|.*~RF[0-9a-fA-F]+\.TMP|\.DS_Store|Icon\r))$`)

func IsServiceName(name string) bool { return serviceNames.MatchString(name) }

func LeftOutOfBackup(name string) bool { return IsServiceName(name) || strings.HasPrefix(name, "~$") }
