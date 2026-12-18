package testenv

import (
	"net/http"
	"sync/atomic"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
)

type fronted struct {
	emu   *driveemulator.Emulator
	front *atomic.Pointer[http.Handler]
}

func frontOf(emu *driveemulator.Emulator) fronted {
	return fronted{emu: emu, front: new(atomic.Pointer[http.Handler])}
}

func (f fronted) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h := f.front.Load(); h != nil {
		(*h).ServeHTTP(w, r)
		return
	}
	f.emu.ServeHTTP(w, r)
}

func (e *Env) Front(h http.Handler) {
	if h == nil {
		e.front.front.Store(nil)
		return
	}
	e.front.front.Store(&h)
}
