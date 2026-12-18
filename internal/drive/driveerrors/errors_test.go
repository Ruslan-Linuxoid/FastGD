package driveerrors_test

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/url"
	"syscall"
	"testing"
	"time"

	"google.golang.org/api/googleapi"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/driveerrors"
)

func TestWhatCountsAsTheNetwork(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		err  error
		want bool
	}{
		"refused connection": {&url.Error{Op: "Get", URL: "https://x", Err: &net.OpError{Op: "dial",
			Err: syscall.ECONNREFUSED}}, true},
		"failed lookup": {&url.Error{Op: "Get", URL: "https://x", Err: &net.DNSError{Err: "no such host",
			Name: "x"}}, true},
		"unknown certificate":         {&url.Error{Op: "Get", URL: "https://x", Err: x509.UnknownAuthorityError{}}, false},
		"certificate of another host": {&url.Error{Op: "Get", URL: "https://x", Err: x509.HostnameError{Host: "x"}}, false},
	} {
		if got := driveerrors.IsNetwork(c.err); got != c.want {
			t.Errorf("%s counts as the network: %v, want %v", name, got, c.want)
		}
	}
}

func TestDailyUploadLimitIsToldByItsWording(t *testing.T) {
	t.Parallel()
	refusal := func(message string) error {
		return &googleapi.Error{Code: 403, Errors: []googleapi.ErrorItem{{Reason: "userRateLimitExceeded", Message: message}}}
	}
	for message, limit := range map[string]bool{
		"User rate limit exceeded.": true,
		"User Rate Limit Exceeded.": false,
		"Rate Limit Exceeded":       false,
		"":                          false,
	} {
		v, _, err := driveerrors.Judge(context.Background(), refusal(message), true)
		if got := errors.Is(err, driveerrors.ErrUploadLimit); got != limit {
			t.Errorf("%q on an upload is the daily limit: %v, want %v", message, got, limit)
		}
		if !limit && v != driveerrors.RateLimited {
			t.Errorf("%q on an upload got the verdict %v, want a refusal by the rate", message, v)
		}
		_, _, err = driveerrors.Judge(context.Background(), refusal(message), false)
		if errors.Is(err, driveerrors.ErrUploadLimit) {
			t.Errorf("%q on a call that uploads nothing is taken for the daily upload limit", message)
		}
	}
}

func TestEachAnswerGetsItsVerdict(t *testing.T) {
	t.Parallel()
	answer := func(code int, reason string) error {
		e := &googleapi.Error{Code: code, Header: http.Header{"Retry-After": {"7"}}}
		if reason != "" {
			e.Errors = []googleapi.ErrorItem{{Reason: reason}}
		}
		return e
	}
	forbidden := func(reason string) error { return answer(http.StatusForbidden, reason) }
	for name, c := range map[string]struct {
		err   error
		want  driveerrors.Verdict
		after time.Duration
		is    error
	}{
		"429":                   {answer(http.StatusTooManyRequests, ""), driveerrors.RateLimited, 7 * time.Second, nil},
		"500":                   {answer(http.StatusInternalServerError, ""), driveerrors.Transient, 7 * time.Second, nil},
		"408":                   {answer(http.StatusRequestTimeout, ""), driveerrors.Refused, 0, nil},
		"500 too large":         {answer(http.StatusInternalServerError, "responseTooLarge"), driveerrors.Refused, 0, nil},
		"404":                   {answer(http.StatusNotFound, "notFound"), driveerrors.Refused, 0, nil},
		"storage full":          {forbidden("storageQuotaExceeded"), driveerrors.Refused, 0, driveerrors.ErrStorageFull},
		"download quota":        {forbidden("downloadQuotaExceeded"), driveerrors.Refused, 0, driveerrors.ErrDownloadQuota},
		"abusive file":          {forbidden("cannotDownloadAbusiveFile"), driveerrors.Refused, 0, driveerrors.ErrAbusive},
		"403 of another reason": {forbidden("insufficientFilePermissions"), driveerrors.Refused, 0, nil},
	} {
		v, after, err := driveerrors.Judge(context.Background(), c.err, false)
		if v != c.want || after != c.after || (c.is != nil && !errors.Is(err, c.is)) {
			t.Errorf("%s: %v after %v, %v; want %v after %v, %v", name, v, after, err, c.want, c.after, c.is)
		}
	}
}

func TestAFailureOfACallGivenUpIsUnknown(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	refused := &googleapi.Error{Code: http.StatusTooManyRequests}
	if v, _, _ := driveerrors.Judge(ctx, refused, false); v != driveerrors.Unknown {
		t.Fatalf("a 429 of a call given up got %v, want Unknown", v)
	}
}

func TestAResponseTooLargeIsNotBusy(t *testing.T) {
	t.Parallel()
	of := func(reason string) error {
		return &googleapi.Error{Code: http.StatusInternalServerError, Errors: []googleapi.ErrorItem{{Reason: reason}}}
	}
	if driveerrors.IsBusy(of("responseTooLarge")) {
		t.Error("a 500 of responseTooLarge counts as Drive being busy")
	}
	if !driveerrors.IsBusy(of("deadlineExceeded")) {
		t.Error("a 500 of deadlineExceeded does not count as Drive being busy")
	}
}
