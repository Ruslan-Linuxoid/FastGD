package stored

import (
	"time"
)

type Ino uint64

const RootIno Ino = 1

type Gone struct {
	Parent Ino
	Name   string
}

type Piece struct {
	Off, Len int64
}

type CachedPiece struct {
	Ino Ino
	ID  string
	Off int64
	Len int64
}

type Remote struct {
	MD5     string
	Version int64
	Mime    string

	Rev string

	SealSize int64
	OpenMD5  string
}

type Sent struct {
	Name    string
	Parent  string
	Trashed bool
	Mtime   time.Time
}

type Session struct {
	Address      string
	Name, Parent string
	Mtime        time.Time
}

type Change struct {
	ID      string
	Removed bool
	Item    Item
}

type Applied struct {
	Before, After *Item
}

type ChangeRule interface {
	Keeps(ch Change, before *Item) (bool, error)
}

type OpState int

const (
	OpQueued OpState = 0

	OpSending OpState = 1

	OpFailed OpState = 2
)
