package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
)

const mountEvery = time.Second

const mountinfoPoint = 4

func awaitMount(ctx context.Context, cfg *config.Config, email string, w io.Writer) error {
	told := ""
	for {

		in := reached(cfg.MountIn)
		want := config.MountFolder(in, email)
		if email == "" {
			want = strings.TrimSuffix(in, string(filepath.Separator)) + string(filepath.Separator)
		}
		if at := mountedAt(want, email == ""); at != "" {
			fmt.Fprintln(w, "Drive is at", at)
			return nil
		}
		if s := serviceStatus(ctx); s != "" && s != told {
			told = s
			fmt.Fprintln(w, "the service:", s)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("no mount yet at %s; fastgd status tells what the service does", cfg.MountIn)
		case <-(clock.Real{}).After(mountEvery):
		}
	}
}

func reached(path string) string {
	path = filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	above := filepath.Dir(path)
	if above == path {
		return path
	}
	return filepath.Join(reached(above), filepath.Base(path))
}

func mountedAt(path string, prefix bool) string {
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return ""
	}
	for line := range strings.Lines(string(data)) {
		f := strings.Fields(line)
		if len(f) <= mountinfoPoint {
			continue
		}
		at := unescapeMount(f[mountinfoPoint])
		if at == path || prefix && strings.HasPrefix(at, path) {
			return at
		}
	}
	return ""
}

func unescapeMount(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func serviceStatus(ctx context.Context) string {
	cmd := exec.CommandContext(ctx, "systemctl", "show", "-p", "StatusText", "--value", "fastgd")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
