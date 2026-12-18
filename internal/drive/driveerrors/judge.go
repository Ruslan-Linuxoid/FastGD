package driveerrors

import (
	"context"
	"errors"
	"net/http"
	"time"

	"google.golang.org/api/googleapi"
)

func Judge(ctx context.Context, err error, upload bool) (Verdict, time.Duration, error) {
	if err != nil && ctx.Err() != nil {
		return Unknown, 0, err
	}
	return judged(err, upload)
}

func judged(err error, upload bool) (Verdict, time.Duration, error) {
	if err == nil {
		return Passed, 0, nil
	}
	var gerr *googleapi.Error
	if !errors.As(err, &gerr) {
		if IsNetwork(err) {
			return Offline, 0, err
		}
		return Unknown, 0, err
	}
	after := retryAfter(gerr.Header)
	switch {
	case gerr.Code == http.StatusTooManyRequests:
		return RateLimited, after, err
	case gerr.Code >= http.StatusInternalServerError && !tooLarge(gerr):
		return Transient, after, err
	case gerr.Code != http.StatusForbidden || len(gerr.Errors) == 0:
		return Refused, 0, err
	}
	return judgedReason(gerr, err, after, upload)
}

func PassesWithRetry(code int) bool {
	return code == http.StatusRequestTimeout || code == http.StatusTooManyRequests
}

func tooLarge(gerr *googleapi.Error) bool {
	for _, e := range gerr.Errors {
		if e.Reason == "responseTooLarge" {
			return true
		}
	}
	return false
}

func judgedReason(gerr *googleapi.Error, err error, after time.Duration, upload bool) (Verdict, time.Duration, error) {
	switch e := gerr.Errors[0]; e.Reason {
	case "storageQuotaExceeded":
		return Refused, 0, errors.Join(ErrStorageFull, err)
	case "downloadQuotaExceeded":
		return Refused, 0, errors.Join(ErrDownloadQuota, err)
	case "cannotDownloadAbusiveFile":
		return Refused, 0, errors.Join(ErrAbusive, err)
	case "userRateLimitExceeded", "rateLimitExceeded":
		if upload && e.Message == uploadLimitMessage {
			return Refused, 0, errors.Join(ErrUploadLimit, err)
		}
		return RateLimited, after, err
	}
	return Refused, 0, err
}
