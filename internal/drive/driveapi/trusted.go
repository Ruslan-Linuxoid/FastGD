package driveapi

import (
	"fmt"
	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
	"net/http"
	"net/url"
	"strings"
)

var errRedirectNotOfDrive = fmt.Errorf("%w: not one of Drive", driveerrors.ErrRedirectAway)

const maxRedirects = 10

func (c *transport) redirectsToDrive(
	next func(*http.Request, []*http.Request) error,
) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if !c.trusted(req.URL.String()) {
			return errRedirectNotOfDrive
		}
		if next != nil {
			return next(req, via)
		}
		if len(via) >= maxRedirects {
			return fmt.Errorf("stopped after %d redirects", maxRedirects)
		}
		return nil
	}
}

func (c *transport) trusted(address string) bool {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return false
	}
	if base, err := url.Parse(c.uploadBase); err == nil && u.Scheme == base.Scheme && u.Host == base.Host {
		return true
	}
	if u.Scheme != "https" {
		return false
	}
	host := "." + u.Hostname()
	for _, suffix := range []string{".googleapis.com", ".google.com", ".googleusercontent.com"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}
