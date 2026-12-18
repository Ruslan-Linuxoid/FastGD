//go:build testhooks

package fstest

import (
	"errors"
	"runtime"
	"strings"
	"sync"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

var ErrDiskRead = errors.New("the disk failed the read")

func FailReads(env *testenv.Env, ino stored.Ino, in string, n int) (arm func()) {
	var mu sync.Mutex
	armed := false
	database.FailItemReads(env.FS.Store(), func(it stored.Item) error {
		if in != "" && !CalledIn(in) {
			return nil
		}
		mu.Lock()
		defer mu.Unlock()
		if !armed || it.Ino != ino {
			return nil
		}
		if n == 0 {
			return nil
		}
		n--
		return ErrDiskRead
	})
	return func() {
		mu.Lock()
		armed = true
		mu.Unlock()
	}
}

func CalledIn(fn string) bool {
	pcs := make([]uintptr, 64)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	for {
		f, more := frames.Next()
		if strings.HasSuffix(f.Function, "/"+fn) {
			return true
		}
		if !more {
			return false
		}
	}
}
