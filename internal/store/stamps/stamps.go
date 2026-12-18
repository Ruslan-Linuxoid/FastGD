package stamps

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

func Nanos(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixNano()
}

func FromNanos(n int64) time.Time {
	if n == 0 {
		return time.Time{}
	}
	return time.Unix(0, n)
}

func ParseNanos(v string) time.Time {
	ns, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return FromNanos(ns)
}

func Of(at time.Time, what string) string { return fmt.Sprintf("%d %s", Nanos(at), what) }

func Parse(v string) (at time.Time, what string, ok bool) {
	ns, what, ok := strings.Cut(v, " ")
	if !ok {
		return time.Time{}, "", false
	}
	return ParseNanos(ns), what, true
}
