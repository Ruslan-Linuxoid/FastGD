package testenv

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestAnAnswerWithNoContentDecodesNothing(t *testing.T) {
	t.Parallel()
	resp := &http.Response{StatusCode: http.StatusNoContent, Body: io.NopCloser(strings.NewReader(""))}
	var v map[string]any
	if err := decodeAnswer(resp, &v); err != nil {
		t.Fatal(err)
	}
}

func TestFrontOfNilTakesTheHandlerAway(t *testing.T) {
	t.Parallel()
	f := frontOf(nil)
	env := &Env{front: f}
	env.Front(http.NotFoundHandler())
	env.Front(nil)
	if f.front.Load() != nil {
		t.Fatal("Front(nil) leaves a handler before the emulator")
	}
}
