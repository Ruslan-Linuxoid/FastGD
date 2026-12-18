package roothelper

import (
	"encoding/json"
	"io"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
)

const PulseEvery = 10 * time.Second

type pulse struct {
	enc   *json.Encoder
	every time.Duration
	last  time.Time
}

func newPulse(enc *json.Encoder, every time.Duration) *pulse {
	return &pulse{enc: enc, every: every, last: clock.Real{}.Now()}
}

func (p *pulse) beat() {
	if p == nil || p.every == 0 || (clock.Real{}).Since(p.last) < p.every {
		return
	}
	p.last = clock.Real{}.Now()
	if err := p.enc.Encode(reply{Going: true}); err != nil {

		p.every = 0
	}
}

func pulseOf(r copyRoot) *pulse {
	if r.h == nil {
		return nil
	}
	return r.h.pulse
}

type pulsing struct {
	io.Reader

	p *pulse
}

func (p pulsing) Read(b []byte) (int, error) {
	n, err := p.Reader.Read(b)
	p.p.beat()
	return n, err
}
