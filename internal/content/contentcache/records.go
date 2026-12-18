package contentcache

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/content/sparse"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

type Records interface {
	Holdings

	DirtyIDs() ([]string, error)

	ByID(id string) (stored.Item, error)

	Knows(id string) (bool, error)

	Pieces(ino stored.Ino) ([]stored.Piece, error)

	AddPiece(ino stored.Ino, off, n int64) error

	ReplacePieces(ino stored.Ino, pieces []stored.Piece) error

	DeletePiece(ino stored.Ino, off int64) error

	DeletePieces(ino stored.Ino) error
}

type Holdings interface {
	CachedPieces() ([]stored.CachedPiece, error)

	Dirty() ([]stored.Item, error)
}

func cleanRoom(pieces []stored.CachedPiece) int64 {
	var n int64
	files := map[stored.Ino]struct{}{}
	for _, p := range pieces {
		n += sparse.PageUp(p.Len)
		files[p.Ino] = struct{}{}
	}
	return n + int64(len(files))*sparse.Page()
}

func Held(h Holdings) (int64, error) {
	pieces, err := h.CachedPieces()
	if err != nil {
		return 0, err
	}
	local, err := h.Dirty()
	if err != nil {
		return 0, err
	}
	var n int64
	for _, p := range pieces {
		n += p.Len
	}
	for _, it := range local {
		if it.LocalOnly() && it.Trashed {
			continue
		}
		n += it.Size
	}
	return n, nil
}
