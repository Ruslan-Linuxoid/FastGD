package folderlist

import (
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
)

type List struct {
	mu   sync.Mutex
	rows []Row

	dir, mountPoint string

	root bool
	log  *slog.Logger

	broken error
}

func Open(dir, mountPoint string, root bool, log *slog.Logger) *List {
	rows, err := Load(dir)
	if err != nil {
		log.Error("the folders of the list are not bound", "err", err)
	}
	return &List{rows: rows, dir: dir, mountPoint: mountPoint, root: root, log: log, broken: err}
}

func (l *List) Lock() { l.mu.Lock() }

func (l *List) Unlock() { l.mu.Unlock() }

func (l *List) Rows() []Row { return l.rows }

func (l *List) RowsNow() []Row {
	l.Lock()
	defer l.Unlock()
	return slices.Clone(l.rows)
}

func (l *List) Append(row Row) error {
	l.rows = append(l.rows, row)
	if err := Save(l.dir, l.rows); err != nil {
		l.rows = l.rows[:len(l.rows)-1]
		return err
	}
	return nil
}

func (l *List) SaveRow(i int, r Row) error {
	rows := slices.Clone(l.rows)
	rows[i] = r
	return l.Replace(rows)
}

func (l *List) Replace(rows []Row) error {
	if err := Save(l.dir, rows); err != nil {
		return err
	}
	l.rows = rows
	return nil
}

func (l *List) Broken() error { return l.broken }

func (l *List) Refusal() error {
	if l.broken != nil {
		return l.broken
	}
	if !l.root {
		return ErrNoRoot
	}
	return nil
}

func (l *List) Source(f Folder) string { return filepath.Join(l.mountPoint, f.Path) }

func (l *List) Dir() string { return l.dir }

func (l *List) MountPoint() string { return l.mountPoint }

func (l *List) Log() *slog.Logger { return l.log }

func (l *List) ForgetCopy(target string) {
	if err := ForgetState(l.dir, target); err != nil {
		l.log.Error("forget what a copy copied", "at", target, "err", err)
	}
}
