package testenv

import (
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator/inprocess"
)

func InBubble(t *testing.T, test func(t *testing.T, env *Env), opts ...driveemulator.Option) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) { test(t, bubbleEnv(t, opts...)) })
}

func bubbleEnv(tb testing.TB, opts ...driveemulator.Option) *Env {
	tb.Helper()
	clk := clock.NewFake(Epoch())
	emu := driveemulator.New(append([]driveemulator.Option{driveemulator.WithClock(clk)}, opts...)...)
	front := frontOf(emu)
	return newEnv(tb, front, clk, nil, "http://emulator", &http.Client{Transport: traced{inprocess.Transport(front)}})
}

func OnBubbleTime() bool { return time.Now().Before(time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)) }
