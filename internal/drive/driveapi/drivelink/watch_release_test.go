package drivelink

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

type counted struct {
	context.Context

	done chan struct{}
	mu   sync.Mutex
	live int
}

func (c *counted) Done() <-chan struct{} { return c.done }

func (c *counted) AfterFunc(func()) func() bool {
	c.mu.Lock()
	c.live++
	c.mu.Unlock()
	var once sync.Once
	return func() bool {
		once.Do(func() {
			c.mu.Lock()
			c.live--
			c.mu.Unlock()
		})
		return true
	}
}

type answering struct{}

func (answering) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok"))}, nil
}

func TestAnEndedRequestLeavesNoChildInItsParent(t *testing.T) {
	t.Parallel()
	parent := &counted{Context: context.Background(), done: make(chan struct{})}
	w := New(Options{}).Watch(answering{})
	for i := range 10 {
		req, err := http.NewRequestWithContext(parent, http.MethodGet, "http://drive.test/", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := w.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		if i%2 == 0 {
			_, err = io.ReadAll(resp.Body)
		}
		if cerr := resp.Body.Close(); err != nil || cerr != nil {
			t.Fatal(err, cerr)
		}
	}
	parent.mu.Lock()
	defer parent.mu.Unlock()
	if parent.live != 0 {
		t.Fatalf("10 requests that ended leave %d children in their parent", parent.live)
	}
}
