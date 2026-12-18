package refusals

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type perSecond struct {
	at   []time.Time
	peak int
}

func (p *perSecond) note(now time.Time) {
	i := 0
	for i < len(p.at) && now.Sub(p.at[i]) >= time.Second {
		i++
	}
	p.at = append(p.at[i:], now)
	p.peak = max(p.peak, len(p.at))
}

func (l *Limits) Count(r *http.Request) {
	l.locked(func() {
		if r.Method != http.MethodGet || strings.HasSuffix(r.URL.Path, "/generateIds") {
			l.writes.note(time.Now())
		} else {
			l.reads.note(time.Now())
		}
	})
}

func (l *Limits) RatePeaks() (reads, writes int) {
	l.locked(func() { reads, writes = l.reads.peak, l.writes.peak })
	return reads, writes
}

func (l *Limits) ResetPeaks() { l.locked(func() { l.reads, l.writes = perSecond{}, perSecond{} }) }

type spent struct {
	at    time.Time
	units int
}

func (l *Limits) SetRateQuota(units int, window time.Duration) {
	l.locked(func() { l.quota, l.window = units, window })
}

func (l *Limits) RateRefusals() (n int) {
	l.locked(func() { n = l.refused })
	return n
}

const (
	costMedia = 200
	costList  = 100
	costWrite = 50
	costOther = 5
)

func cost(r *http.Request) int {
	switch {
	case r.Method == http.MethodGet && IsMedia(r):
		return costMedia
	case r.Method == http.MethodGet && (r.URL.Path == "/drive/v3/files" || r.URL.Path == "/drive/v3/changes"):
		return costList
	case r.Method == http.MethodPost || r.Method == http.MethodPatch:
		return costWrite
	}
	return costOther
}

func IsMedia(r *http.Request) bool { return r.URL.Query().Get("alt") == "media" }

func (l *Limits) Refuse(w http.ResponseWriter, r *http.Request) (refused bool) {
	l.locked(func() { refused = l.injected(w, r) || l.uploadRefused(w, r) || l.overRate(w, r) })
	return refused
}

func (l *Limits) injected(w http.ResponseWriter, r *http.Request) bool {
	if p := l.path; p.path != "" && r.URL.Path == p.path && (p.reads || r.Method != http.MethodGet) {
		WriteError(w, p.code, p.reason, "injected failure")
		return true
	}
	if l.fail.count > 0 {
		l.fail.count--
		if l.fail.after > 0 {

			w.Header().Set("Retry-After", strconv.Itoa(int((l.fail.after+time.Second-1)/time.Second)))
		}
		WriteError(w, l.fail.code, l.fail.reason, "injected failure")
		return true
	}
	return false
}

func (l *Limits) uploadRefused(w http.ResponseWriter, r *http.Request) bool {

	chunk := r.Method == http.MethodPut && !strings.HasPrefix(r.Header.Get("Content-Range"), "bytes */")
	upload := strings.HasPrefix(r.URL.Path, "/upload/")
	if l.onChunks {
		upload = upload && chunk
	} else {
		upload = upload && r.Method != http.MethodPut
	}
	switch {
	case upload && l.storageFull:
		WriteError(w, http.StatusForbidden, "storageQuotaExceeded", "The user's Drive storage quota has been exceeded.")
		return true
	case upload && l.uploadLimit:
		WriteError(w, http.StatusForbidden, "userRateLimitExceeded", "User rate limit exceeded.")
		return true
	}
	return false
}

func (l *Limits) overRate(w http.ResponseWriter, r *http.Request) bool {
	if l.quota == 0 {
		return false
	}
	now := time.Now()
	used, i := 0, 0
	for i < len(l.spent) && now.Sub(l.spent[i].at) >= l.window {
		i++
	}
	l.spent = l.spent[i:]
	for _, s := range l.spent {
		used += s.units
	}
	c := cost(r)
	if used+c > l.quota {

		l.refused++
		if l.refused%2 == 0 {
			WriteError(w, http.StatusTooManyRequests, "rateLimitExceeded", "Rate Limit Exceeded")
		} else {
			WriteError(w, http.StatusForbidden, "userRateLimitExceeded", "User Rate Limit Exceeded.")
		}
		return true
	}
	l.spent = append(l.spent, spent{now, c})
	return false
}

func WriteError(w http.ResponseWriter, code int, reason, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)

	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": message,
			"errors":  []map[string]string{{"domain": "global", "reason": reason, "message": message}},
		},
	})
}
