package filesystem_test

import (
	"testing"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func TestAFirstStartWithoutTheNetworkWaitsForIt(t *testing.T) {
	testenv.InBubble(t, func(t *testing.T, env *testenv.Env) {
		env.Emu.WriteFile(env.Emu.Root(), "a.txt", []byte("a"))
		env.Emu.SetOffline(true)
		opened := make(chan error, 1)
		go func() {
			_, err := env.Open()
			opened <- err
		}()
		testenv.WaitUntil(t, func() bool {
			env.Clock.Advance(time.Minute)
			return len(env.Logs("the first read of Drive waits")) > 1
		})
		select {
		case err := <-opened:
			t.Fatalf("the start ended without the network: %v", err)
		default:
		}
		env.Emu.SetOffline(false)
		var err error
		testenv.WaitUntil(t, func() bool {
			select {
			case err = <-opened:
				return true
			default:
				env.Clock.Advance(time.Minute)
				return false
			}
		})
		if err != nil {
			t.Fatalf("the start after the network came back: %v", err)
		}
		if _, err := env.Resolve("a.txt"); err != nil {
			t.Fatalf("a.txt after the start: %v", err)
		}
	})
}
