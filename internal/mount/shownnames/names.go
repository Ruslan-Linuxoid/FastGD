package shownnames

import (
	"iter"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const slashStandIn = "\uff0f"

const nulStandIn = "\u2400"

var shownBytes = strings.NewReplacer("/", slashStandIn, "\x00", nulStandIn)

func Shown(name string) string { return shownBytes.Replace(name) }

func Group(full string) string {
	if len(full) <= MaxName {
		return full
	}
	stem, ext := splitExt(full)
	return fitted(stem, "", ext)
}

func fitted(stem, tail, ext string) string {
	return cutUTF8(stem, MaxName-len(tail)-len(ext)) + tail + ext
}

const MaxName = 1024

func Plain(dname string) bool { return dname != "" && dname != "." && dname != ".." }

func Numbered(dname string, n int) string {
	stem, ext := splitExt(dname)
	num := "(" + strconv.Itoa(n) + ")"
	if stem != "" {
		num = " " + num
	}
	return fitted(stem, num, ext)
}

func cutUTF8(s string, n int) string {
	if n >= len(s) {
		return s
	}
	if n <= 0 {
		return ""
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

const numberRoom = 32

func splitExt(name string) (stem, ext string) {
	ext = path.Ext(name)
	stem = name[:len(name)-len(ext)]
	if stem == "" || ext == "." || len(ext)+numberRoom > MaxName {

		return name, ""
	}
	return stem, ext
}

func DriveName(display string) string { return strings.ReplaceAll(display, slashStandIn, "/") }

type Candidate struct {
	Made time.Time
	ID   string
}

func Before(a, b Candidate) int {
	if c := a.Made.Compare(b.Made); c != 0 {
		return c
	}
	return strings.Compare(a.ID, b.ID)
}

func NumberedAfter(dname string, last int) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		for k := last + 1; ; k++ {
			if !yield(k, Numbered(dname, k)) {
				return
			}
		}
	}
}

func Yields(holderHidden, askerLost bool) bool { return holderHidden || askerLost }
