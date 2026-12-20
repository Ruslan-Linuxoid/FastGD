package signin

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"golang.org/x/oauth2"
)

const loginTimeout = 10 * time.Minute

func Login(
	ctx context.Context, cfg *oauth2.Config, listen string, out io.Writer, open func(string), hc *http.Client,
) (*oauth2.Token, error) {
	return loginHooked(ctx, cfg, listen, out, open, hc, nil)
}

func loginHooked(
	ctx context.Context, cfg *oauth2.Config, listen string, out io.Writer, open func(string), hc *http.Client,
	handedOver func(step string) error,
) (*oauth2.Token, error) {
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", listen)
	if err != nil {
		return nil, err
	}
	defer ln.Close()
	c := *cfg

	c.RedirectURL = fmt.Sprintf("http://127.0.0.1:%d/", ln.Addr().(*net.TCPAddr).Port)
	state := rand.Text()
	verifier := oauth2.GenerateVerifier()
	got := make(chan result, 1)
	srv := &http.Server{Handler: redirect{state: state, got: got, handedOver: handedOver}, ReadHeaderTimeout: time.Minute}
	go srv.Serve(ln)
	defer srv.Close()
	address := c.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.ApprovalForce, oauth2.S256ChallengeOption(verifier))
	fmt.Fprintf(out, "open this address in a browser and sign in with the Google account of the Drive:\n\n%s\n\n",
		address)
	if open != nil {
		open(address)
	}
	ctx, cancel := context.WithTimeout(ctx, loginTimeout)
	defer cancel()
	var r result
	select {
	case r = <-got:
	case <-ctx.Done():
		return nil, fmt.Errorf("no sign-in came: %w", ctx.Err())
	}
	if r.err != nil {
		return nil, r.err
	}
	t, err := c.Exchange(context.WithValue(ctx, oauth2.HTTPClient, onItsHost(hc)), r.code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, fmt.Errorf("exchange the code for a token: %w", err)
	}
	if t.RefreshToken == "" {
		return nil, errors.New("Google gave no refresh token")
	}
	return t, nil
}

type result struct {
	code string
	err  error
}

type redirect struct {
	state string
	got   chan<- result

	handedOver func(step string) error
}

const stepHandedOver = "handed over"

func (h redirect) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("state") != h.state {
		http.Error(w, "this is not the answer to the sign-in under way", http.StatusBadRequest)
		return
	}
	res := result{code: q.Get("code")}
	if e := q.Get("error"); e != "" || res.code == "" {
		res = result{err: fmt.Errorf("the sign-in failed: %q", e)}
	}
	if res.err != nil {

		w.Header().Set("X-Content-Type-Options", "nosniff")
		sendBrowser(w, http.StatusBadRequest, "the sign-in failed, see the terminal\n")
	} else {
		sendBrowser(w, http.StatusOK, "the sign-in came back: the terminal tells how it ends, and the window can be closed\n")
	}
	h.handOver(res)
}

func (h redirect) handOver(res result) {
	select {
	case h.got <- res:
	default:
	}
	if h.handedOver != nil {
		_ = h.handedOver(stepHandedOver)
	}
}

func sendBrowser(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(text)))
	w.WriteHeader(status)
	_, _ = io.WriteString(w, text)
	_ = http.NewResponseController(w).Flush()
}
