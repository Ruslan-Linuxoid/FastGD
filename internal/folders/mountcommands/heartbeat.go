package mountcommands

import (
	"errors"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
)

func (c Client) whileAnswering(long func() (string, error)) (string, error) {
	type answer struct {
		text string
		err  error
	}
	done := make(chan answer, 1)
	go func() {
		text, err := long()
		done <- answer{text, err}
	}()
	beat := clock.Real{}.NewTicker(modeWait)
	defer beat.Stop()
	for {
		select {
		case a := <-done:
			return a.text, a.err
		case <-beat.C():
			if _, err := c.List(); errors.Is(err, ErrNoAnswer) {

				select {
				case a := <-done:
					return a.text, a.err
				default:
					return "", err
				}
			}
		}
	}
}
