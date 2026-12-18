//go:build testhooks

package signin_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/signin"
)

func TestANewSignInWhoseAccountCannotBeReadWaits(t *testing.T) {
	t.Parallel()
	mountSignedIn(t, func(m *signedIn) {
		m.revoked(t)
		m.g.mu.Lock()
		m.g.refresh["r2"] = true
		m.g.mu.Unlock()
		email := signin.EmailFile(m.tokenFile)
		if err := os.Remove(email); err != nil {
			t.Fatal(err)
		}

		if err := os.Mkdir(email, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := signin.SaveToken(m.tokenFile, &oauth2.Token{RefreshToken: "r2", AccessToken: "x",
			Expiry: time.Now().Add(-time.Hour)}); err != nil {
			t.Fatal(err)
		}
		m.g.count()
		time.Sleep(5 * time.Minute)
		if n := m.g.count(); n != 0 {
			t.Errorf("Google got %d requests with a sign-in of an account not read", n)
		}
		if logs := m.log.take(); len(logs) != 1 || !strings.Contains(logs[0], "cannot be read") {
			t.Errorf("the account that cannot be read is told by %q, want one line", logs)
		}
		if err := os.Remove(email); err != nil {
			t.Fatal(err)
		}
		m.signIn(t, "r2", "you@example.com")
		time.Sleep(5 * time.Minute)
		if !m.uploaded("new.txt") {
			t.Error("new.txt is not in Drive once the account of the sign-in reads")
		}
	})
}
