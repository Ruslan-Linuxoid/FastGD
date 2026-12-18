package roothelper

import (
	"errors"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
)

type reply struct {
	Error string `json:"error,omitempty"`

	Code string `json:"code,omitempty"`
	Path string `json:"path,omitempty"`

	Free int64 `json:"free,omitempty"`

	MD5     string       `json:"md5,omitempty"`
	Entries []LocalEntry `json:"entries,omitempty"`

	Seen *LocalEntry `json:"seen,omitempty"`

	Switches []rootfiles.Switch `json:"switches,omitempty"`

	Going bool `json:"going,omitempty"`
}

const (
	CodeNotApproved  = "not-approved"
	CodePlaceTaken   = "place-taken"
	CodeOutsidePlace = "outside-place"
	CodeNotSame      = "not-same"
	CodeNotEmpty     = "not-empty"
)

var ErrNotSame = errors.New("the file is not the one the copy left at the place")

var ErrNotEmpty = errors.New("the folder holds items")

type full struct{ error }

func (f full) Is(target error) bool { return target == ErrNotEmpty }

func (f full) Unwrap() error { return f.error }

var ErrOutsidePlace = errors.New("the path leaves its place")

type leaves struct{ error }

func (l leaves) Is(target error) bool { return target == ErrOutsidePlace }

func (l leaves) Unwrap() error { return l.error }

var refusals = map[string]error{
	CodeNotApproved:  folderlist.ErrNotApproved,
	CodePlaceTaken:   folderlist.ErrPlaceTaken,
	CodeOutsidePlace: ErrOutsidePlace,
	CodeNotSame:      ErrNotSame,
	CodeNotEmpty:     ErrNotEmpty,
}

func codeOf(err error) string {
	for _, code := range []string{CodeNotApproved, CodeOutsidePlace, CodeNotSame, CodePlaceTaken, CodeNotEmpty} {
		if errors.Is(err, refusals[code]) {
			return code
		}
	}
	return ""
}

type refusal struct {
	text string
	is   error
}

func (r *refusal) Error() string { return r.text }

func (r *refusal) Unwrap() error { return r.is }

func Refusal(text, code string) error {
	if is, ok := refusals[code]; ok {
		return &refusal{text: text, is: is}
	}
	return errors.New(text)
}
