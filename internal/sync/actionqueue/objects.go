package actionqueue

import (
	"slices"
	"strings"
)

type objectKind uint8

const (
	ofFile objectKind = iota + 1
	ofPiece
	ofPlace
	ofSubtree
	ofNamed
)

type Object struct {
	of    objectKind
	ino   uint64
	piece int64

	name string

	chain []string
}

func File(ino uint64) Object { return Object{of: ofFile, ino: ino} }

func pieceOf(ino uint64, n int64) Object { return Object{of: ofPiece, ino: ino, piece: n} }

func Place(path string) Object { return Object{of: ofPlace, name: strings.TrimRight(path, "/")} }

func Subtree(chain ...string) Object { return Object{of: ofSubtree, chain: chain} }

var (
	DriveToken = Object{of: ofNamed, name: "token"}

	ResealList = Object{of: ofNamed, name: "reseal"}

	MountTable = Object{of: ofNamed, name: "mounts"}
)

func (o Object) onFile() bool { return o.of == ofFile || o.of == ofPiece }

func overlap(a, b Object, exact bool) bool {
	if a.onFile() && b.onFile() {
		return filesMeet(a, b)
	}
	if a.of != b.of {
		return false
	}
	switch a.of {
	case ofPlace:
		return placesMeet(a.name, b.name, exact)
	case ofSubtree:
		return subtreesMeet(a.chain, b.chain, exact)
	default:
		return a.name == b.name
	}
}

func filesMeet(a, b Object) bool {
	return a.ino == b.ino && (a.of == ofFile || b.of == ofFile || a.piece == b.piece)
}

func placesMeet(a, b string, exact bool) bool {
	return a == b || !exact && (inPlace(a, b) || inPlace(b, a))
}

func subtreesMeet(a, b []string, exact bool) bool {
	switch {
	case len(a) == 0 || len(b) == 0:
		return false
	case exact:
		return a[0] == b[0]
	}
	return slices.Contains(b, a[0]) || slices.Contains(a, b[0])
}

func inPlace(at, in string) bool { return strings.HasPrefix(in, at+"/") }
