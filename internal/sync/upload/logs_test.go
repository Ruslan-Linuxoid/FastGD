package upload_test

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
)

type logged struct {
	mu    sync.Mutex
	lines []string
}

func (l *logged) Enabled(context.Context, slog.Level) bool { return true }

func (l *logged) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder
	b.WriteString(r.Message)
	r.Attrs(func(a slog.Attr) bool {
		fmt.Fprintf(&b, " %s=%v", a.Key, a.Value)
		return true
	})
	l.mu.Lock()
	l.lines = append(l.lines, b.String())
	l.mu.Unlock()
	return nil
}

func (l *logged) WithAttrs([]slog.Attr) slog.Handler { return l }

func (l *logged) WithGroup(string) slog.Handler { return l }

func (s *stand) logs(text string) []string {
	s.log.mu.Lock()
	defer s.log.mu.Unlock()
	var out []string
	for _, line := range s.log.lines {
		if strings.Contains(line, text) {
			out = append(out, line)
		}
	}
	return out
}
