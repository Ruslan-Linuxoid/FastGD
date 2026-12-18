//go:build testhooks

package localedits

import (
	"strconv"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (m *Files) BeforeRecord(fn func() error) {
	m.over(stepRecord, func(string) error {
		if fn == nil {
			return nil
		}
		return fn()
	})
}

func (m *Files) FailLooks(fn func(stored.Ino) error) {
	m.over(stepLook, func(ino string) error {
		n, err := strconv.ParseUint(ino, 10, 64)
		if fn == nil || err != nil {
			return err
		}
		return fn(stored.Ino(n))
	})
}

func (m *Files) BeforeFetch(fn func()) {
	m.over(stepFetch, func(string) error {
		fn()
		return nil
	})
}

func (m *Files) BeforeFlush(fn func(id string) error) { m.over(stepFlush, fn) }

func (m *Files) over(step string, fn func(rest string) error) {
	prev := m.fault.Load()
	fault := func(at string) error {
		if rest, ok := strings.CutPrefix(at, step); ok {
			return fn(rest)
		}
		if prev == nil {
			return nil
		}
		return (*prev)(at)
	}
	m.fault.Store(&fault)
}
