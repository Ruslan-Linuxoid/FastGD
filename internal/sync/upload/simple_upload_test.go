//go:build testhooks

package upload_test

import (
	"io"
	"net/http"
	"sync"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/testenv"
)

func driveContent(env *testenv.Env, name string) (content []byte, ok bool) {
	for _, f := range env.Emu.Children(env.Emu.Root()) {
		if f.Name == name {
			got, _ := env.Emu.Get(f.ID)
			return got.Content, true
		}
	}
	return nil, false
}

type bodyHook struct {
	io.ReadCloser

	n    int
	read int
	fn   func()
	once *sync.Once
}

func (b *bodyHook) Read(p []byte) (int, error) {
	k, err := b.ReadCloser.Read(p)
	b.read += k
	if b.read >= b.n {
		b.once.Do(b.fn)
	}
	return k, err
}

type hookTransport struct {
	next http.RoundTripper

	match func(*http.Request) bool
	n     int
	fn    func()
	once  sync.Once
}

func (h *hookTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil && h.match(r) {
		r2 := r.Clone(r.Context())
		r2.Body = &bodyHook{ReadCloser: r.Body, n: h.n, fn: h.fn, once: &h.once}
		r = r2
	}
	return h.next.RoundTrip(r)
}

func TestWriteDuringASimpleUploadNeverMixesVersions(t *testing.T) {
	t.Parallel()
	for name, update := range map[string]bool{"create": false, "update": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			requireWriteDuringSimpleUpload(t, update)
		})
	}
}
