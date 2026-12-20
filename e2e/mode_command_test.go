//go:build e2e

package e2e

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/mountcommands"
)

type modeCommand struct {
	mu   sync.Mutex
	done bool
	out  string
	err  error
}

func startMode(t *testing.T, d *daemon, place, mode string) *modeCommand {
	t.Helper()
	cmd := rootCmd(context.Background(), daemonBin(t), "mount", "mode", "--config",
		filepath.Join(d.dir, "config.toml"), place, mode)
	m := &modeCommand{}
	go func() {

		out, err := cmd.CombinedOutput()
		m.mu.Lock()
		m.done, m.out, m.err = true, string(out), err
		m.mu.Unlock()
	}()
	t.Cleanup(func() { t.Log(m.told(place, mode)) })
	return m
}

func (m *modeCommand) told(place, mode string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.done {
		return "mount mode " + place + " " + mode + " still runs"
	}
	return "mount mode " + place + " " + mode + " ended with " + errText(m.err) + ":\n" + m.out
}

func errText(err error) string {
	if err == nil {
		return "exit 0"
	}
	return err.Error()
}

func (m *modeCommand) unless(t *testing.T, cond func() bool) func() bool {
	t.Helper()
	return func() bool {
		m.mu.Lock()
		done, out, err := m.done, m.out, m.err
		m.mu.Unlock()
		if done && err != nil && !brokenOffIn(out) {
			t.Fatalf("mount mode failed: %v:\n%s", err, out)
		}
		return cond()
	}
}

func brokenOffIn(out string) bool {
	words := []string{mountcommands.ErrNoAnswer.Error(), "the daemon gave no answer", "the daemon is not running"}
	for _, w := range words {
		if strings.Contains(out, w) {
			return true
		}
	}
	return false
}
