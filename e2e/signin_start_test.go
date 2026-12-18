//go:build e2e

package e2e

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveemulator"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/signin"
)

func refusingGoogle(t *testing.T) *httptest.Server {
	t.Helper()
	g := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := r.ParseForm(); err != nil || r.Form.Get("refresh_token") != "new" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_grant","error_description":"Token has been expired or revoked."}`)
			return
		}
		_, _ = io.WriteString(w, `{"access_token":"at","token_type":"Bearer","expires_in":3600}`)
	}))
	t.Cleanup(g.Close)
	return g
}

func signIn(token, refresh string) error {
	return signin.SaveToken(token, &oauth2.Token{AccessToken: "old", RefreshToken: refresh,
		Expiry: time.Now().Add(-time.Hour)})
}

func TestAFirstStartWithARefusedSignInWaitsForANewOne(t *testing.T) {
	e := startEmu(t)
	e.WriteFile(e.Root(), "a.txt", []byte("the content of a"))
	g := refusingGoogle(t)
	dir := t.TempDir()
	client := filepath.Join(dir, "client_id.json")
	if err := os.WriteFile(client, []byte(`{"installed":{"client_id":"id","client_secret":"s","auth_uri":"`+
		g.URL+`/auth","token_uri":"`+g.URL+`/token"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	token := filepath.Join(dir, "token.json")
	if err := signIn(token, "old"); err != nil {
		t.Fatal(err)
	}
	if err := signin.SaveEmail(token, driveemulator.Email); err != nil {
		t.Fatal(err)
	}
	d := newDaemonIn(t, e, dir, client, token)
	d.readyIn = 2 * time.Minute
	type seen struct {
		status  string
		mounted bool
		err     error

		at time.Time
	}
	got := make(chan seen, 1)
	go func() {

		s := seen{status: statusOnceRefused(t, dir), mounted: liveMount(d.mnt)}
		s.err, s.at = signIn(token, "new"), time.Now()
		got <- s
	}()
	d.start()
	s := <-got
	if s.err != nil {
		t.Fatal(s.err)
	}

	if took := time.Since(s.at); took > 5*pollEvery {
		t.Fatalf("the mount came %v after the new sign-in, want %v at most", took, 5*pollEvery)
	}
	if !strings.Contains(s.status, "run fastgd auth") || s.mounted {
		t.Fatalf("with the sign-in refused, the mount is up %v and status tells:\n%s", s.mounted, s.status)
	}
	requireContent(t, d.path("a.txt"), "the content of a")
	d.logsOnce("Drive does not take the sign-in")
	if st := status(t, d); strings.Contains(st, "sign-in:") {
		t.Fatalf("status still tells of the refusal once signed in:\n%s", st)
	}
}

func statusOnceRefused(t *testing.T, dir string) string {
	t.Helper()
	var out []byte
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		out, _ = exec.CommandContext(t.Context(), daemonBin(t), "status", "--config",
			filepath.Join(dir, "config.toml")).CombinedOutput()
		if strings.Contains(string(out), "run fastgd auth") {
			break
		}
	}
	return string(out)
}
