package foldercopy

import (
	"path/filepath"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

func (m *Copies) Holds(r folderlist.Row, src string) (func(roothelper.LocalEntry) (bool, string), error) {
	if r.Mode == folderlist.Stream {
		return func(roothelper.LocalEntry) (bool, string) { return true, "" }, nil
	}
	had, err := loadKept(m.l.Dir(), r, sealedFolder(m.Mount(), r))
	if err != nil {
		return nil, err
	}
	return func(e roothelper.LocalEntry) (bool, string) {
		rec, ok := had[e.Rel]
		if e.Dir || !ok {
			return ok || e.Dir && r.Mode != folderlist.Download, ""
		}
		want := rec.md5Of()
		told := func() string {
			if want == "" {

				want, _ = m.copier.SumOf(filepath.Join(src, rec.inDrive(e.Rel)))
			}
			return want
		}
		held := rec.takenOff(e, told, func() (string, error) { return m.copier.Sum(r.Target, src, e.Rel) })
		return held, want
	}, nil
}
