package foldercopy

import (
	"log/slog"
	"testing"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

type readOnlyMount struct{ Mount }

func (readOnlyMount) ReadOnly() bool { return true }

type noPuts struct {
	StepTaker

	t *testing.T
}

func (s noPuts) Put(req roothelper.PutStep) (string, string, error) {
	s.t.Errorf("a read-only daemon puts %s in Drive", req.Dest)
	return "", "", nil
}

func TestAStepTowardsDriveOfAReadOnlyDaemonWaits(t *testing.T) {
	t.Parallel()
	list := folderlist.Open(t.TempDir(), "", false, slog.New(slog.DiscardHandler))
	old := kept{MD5: md5A}
	for _, a := range []action{
		{do: toDrive, dest: "a.txt", replace: true}, {do: dirToDrive, dest: "a.txt"},
		{do: trashInDrive}, {do: shelve}, {do: goneDir, dest: "a.txt"},
	} {
		p := &pass{m: New(list, noPuts{t: t}, nil, nil), folders: readOnlyMount{},
			row: folderlist.Row{Mode: folderlist.Mirror, Target: "/srv/place"}, now: map[string]kept{}}
		p.do(item{path: "a.txt", l: asLeft, rec: old, agreed: true}, a)
		if p.now["a.txt"] != old || p.acted || p.sent || !p.failed {
			t.Errorf("step %d: the copy keeps %+v, acted %v, sent %v, failed %v; want %+v kept and the place "+
				"out of line", a.do, p.now["a.txt"], p.acted, p.sent, p.failed, old)
		}
	}
}
