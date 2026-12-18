package testenv

import (
	"net/http"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator/inprocess"
)

func (e *Env) Beside() *Env {
	e.T.Helper()
	if e.Srv == nil {
		client := &http.Client{Transport: traced{inprocess.Transport(e.front)}}
		return newEnv(e.T, e.front, e.Clock, nil, "http://emulator", client)
	}
	return newEnv(e.T, e.front, e.Clock, e.Srv, e.Srv.URL, e.hc)
}
