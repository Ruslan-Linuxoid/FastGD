package signin

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTheBrowserGetsItsAnswerBeforeTheSignInEnds(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		back    url.Values
		status  int
		text    string
		nosniff string
		failed  bool
	}{
		{"code", url.Values{"code": {"c1"}}, http.StatusOK, "the sign-in came back:", "", false},
		{"refusal", url.Values{"error": {"access_denied"}}, http.StatusBadRequest,
			"the sign-in failed, see the terminal\n", "nosniff", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			status, header, body, got := comeBackAsLoginEnds(t, c.back)
			if sniff := header.Get("X-Content-Type-Options"); status != c.status || !strings.HasPrefix(body, c.text) ||
				sniff != c.nosniff {
				t.Fatalf("the browser got %d %q with X-Content-Type-Options %q; want %d %q with %q",
					status, body, sniff, c.status, c.text, c.nosniff)
			}
			if (got.err != nil) != c.failed || (got.tok == nil) != c.failed {
				t.Fatalf("the sign-in gave %+v, %v", got.tok, got.err)
			}
		})
	}
}

func comeBackAsLoginEnds(t *testing.T, back url.Values) (int, http.Header, string, login) {
	t.Helper()
	var challenge atomic.Pointer[string]
	cfg := google(t, func(form url.Values) (int, string) { return codeAnswer(form, *challenge.Load()) })
	ended := make(chan login, 1)

	sent := make(chan (<-chan login), 1)
	address, done := startLoginHooked(t, cfg, func(string) error {
		ended <- <-(<-sent)
		return nil
	})
	sent <- done
	c := address.Query().Get("code_challenge")
	challenge.Store(&c)
	back.Set("state", address.Query().Get("state"))
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		address.Query().Get("redirect_uri")+"?"+back.Encode(), http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	got := <-ended
	if err != nil {
		t.Fatalf("the browser came back to %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("the browser read %q, %v", body, err)
	}
	return resp.StatusCode, resp.Header, string(body), got
}
