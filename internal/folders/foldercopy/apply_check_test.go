package foldercopy

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

type stepsAsked struct {
	StepTaker

	asked *[]roothelper.CopyStep
	err   error
}

func (s stepsAsked) Step(req roothelper.CopyStep) (string, error) {
	*s.asked = append(*s.asked, req)
	return req.Rel, s.err
}

func (s stepsAsked) PlaceFile(req roothelper.CopyStep) (roothelper.LocalEntry, error) {
	rel, err := s.Step(req)
	return roothelper.LocalEntry{Rel: rel}, err
}

func TestACopyToThePlaceChecksTheMD5OfDrive(t *testing.T) {
	t.Parallel()
	var asked []roothelper.CopyStep
	read := errors.New("the copy read another content than Drive holds")
	list := folderlist.Open(t.TempDir(), "", false, slog.New(slog.DiscardHandler))
	p := &pass{m: New(list, stepsAsked{asked: &asked, err: read}, nil, nil),
		row: folderlist.Row{Mode: folderlist.Mirror, Target: "/srv/place"}, now: map[string]kept{}}
	for _, d := range []folderlist.CopyEntry{{Path: "a.txt", MD5: md5A, Version: md5A},
		{Path: "b.txt", MD5: md5A, Version: md5A, Ahead: true}, {Path: "c.gdoc", Version: "1"}} {
		if err := p.toPlace(d, action{do: toPlace, rel: d.Path, replace: true}); !errors.Is(err, read) {
			t.Fatalf("the copy of %s ended with %v, want the failure of the helper", d.Path, err)
		}
	}
	if len(asked) != 3 || !asked[0].Check || asked[1].Check || asked[2].Check || asked[0].MD5 != md5A {
		t.Fatalf("the helper was asked %+v; want the md5 of Drive checked for a.txt alone", asked)
	}
	if len(p.now) != 0 {
		t.Fatalf("the copy keeps %v of copies the helper refused", p.now)
	}
}
