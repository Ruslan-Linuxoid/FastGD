package foldercopy

import (
	"log/slog"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

type putsAndSums struct {
	StepTaker

	put, later string
}

func (s putsAndSums) Put(req roothelper.PutStep) (string, string, error) { return req.Dest, s.put, nil }

func (s putsAndSums) Sum(string, string, string) (string, error) { return s.later, nil }

func TestABackupKeepsTheMD5OfWhatWentToDrive(t *testing.T) {
	t.Parallel()
	list := folderlist.Open(t.TempDir(), "", false, slog.New(slog.DiscardHandler))
	steps := putsAndSums{put: md5A, later: md5B}
	p := &pass{m: New(list, steps, nil, nil), row: folderlist.Row{Mode: folderlist.Backup, Target: "/srv/place"},
		now: map[string]kept{}}
	it := item{path: "a.txt", l: asLeft}
	if err := p.toDrive(it, action{do: toDrive, dest: "a.txt", replace: true, sum: true}); err != nil {
		t.Fatal(err)
	}
	rec := p.now["a.txt"]
	if rec.MD5 != md5A {
		t.Fatalf("the copy keeps the md5 %s of the file, want %s, of what went to Drive", rec.MD5, md5A)
	}

	after := *asLeft
	after.Ctime++
	if rec.leftAt(after, rec.md5Of(), func() (string, error) { return steps.Sum("", "", "") }) {
		t.Error("a file changed right after it went to Drive is taken for the one the copy left")
	}
	it = item{path: "a.txt", l: &after, rec: rec, agreed: true, file: fixedSum(md5B)}
	if got := decideBackup(it); got.do != toDrive {
		t.Errorf("the next pass decides %+v of the file, want it put in Drive", got)
	}
}
