package linkedfolders

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/foldercopy"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/modeswitch"
	"github.com/Ruslan-Linuxoid/FastGD/internal/mount/mounttable"
	"github.com/Ruslan-Linuxoid/FastGD/internal/sync/actionqueue"
)

type Manager struct {
	b *bindings

	l    *folderlist.List
	bind *modeswitch.Binding

	copies   *foldercopy.Copies
	switcher *modeswitch.Switch

	kick chan struct{}

	copyEvery time.Duration
}

type bindings struct {
	clock clock.Clock
	l     *folderlist.List
	bind  *modeswitch.Binding

	mounts Mounts

	dev uint64

	told map[string]failure

	q *actionqueue.Queue

	mount atomic.Pointer[Mount]
}

func New(o Options) *Manager {
	l := folderlist.Open(o.Dir, o.MountPoint, o.Root, o.Log)
	bind := modeswitch.NewBinding(l, o.Helper, o.Mounts)
	clk := o.clock()
	copies := foldercopy.New(l, o.Steps, o.Watcher, clk)
	q := o.Queue
	if q == nil {
		q = actionqueue.New()
	}
	return &Manager{l: l, bind: bind, copies: copies,
		switcher:  modeswitch.New(l, copies, bind, q, o.Journal, o.SwitchFault),
		b:         &bindings{l: l, bind: bind, mounts: o.Mounts, told: map[string]failure{}, q: q, clock: clk},
		kick:      make(chan struct{}, 1),
		copyEvery: o.copyEvery()}
}

func (m *Manager) SetMode(ctx context.Context, target string, mode folderlist.Mode) (string, error) {
	return m.switcher.SetMode(ctx, target, mode)
}

type Added string

const (
	AddedBound       Added = "bound"
	AddedPending     Added = "added: the daemon has no helper, so the folder is bound from its next start on"
	AddedCopied      Added = "added: the folder is being copied"
	AddedCopyPending Added = "added: the daemon has no helper, so the folder is copied from its next start on"
)

func (m *Manager) Add(ctx context.Context, path, target string, mode folderlist.Mode, sealed bool) (Added, error) {
	if err := m.l.Refusal(); err != nil {
		return "", err
	}
	t, err := m.b.q.Acquire(ctx, true, actionqueue.MountChange, actionqueue.Place(filepath.Clean(target)))
	if err != nil {
		return "", err
	}
	defer t.Done()
	if listed, err := m.listedAt(path, target, mode); err != nil || listed {
		return AddedListed, err
	}
	if mode != folderlist.Stream {
		return m.addCopy(path, target, mode, sealed)
	}
	return m.addStream(path, target, sealed)
}

func (m *Manager) Remove(ctx context.Context, target string) error {
	if m.l.Broken() != nil {
		return m.l.Broken()
	}
	target = folderlist.PlaceOf(target)
	t, err := m.b.q.Acquire(ctx, true, actionqueue.MountChange, actionqueue.Place(target))
	if err != nil {
		return err
	}
	defer t.Done()
	if !slices.ContainsFunc(m.l.RowsNow(), func(r folderlist.Row) bool { return r.Target == target }) {
		return fmt.Errorf("%s is not in the list", target)
	}
	if err := m.bind.Unbind(target); err != nil {
		return err
	}
	if err := m.removed(target); err != nil {
		return err
	}
	m.copies.Forget(target)
	m.l.ForgetCopy(target)
	return nil
}

type Listed struct {
	folderlist.Row

	Path string `json:"path"`
}

func (m *Manager) List(ctx context.Context) ([]Listed, error) {
	if m.l.Broken() != nil {
		return nil, m.l.Broken()
	}
	t, err := m.b.q.Acquire(ctx, true, actionqueue.MountList, actionqueue.MountTable)
	if err != nil {
		return nil, err
	}
	defer t.Done()
	rows, out := m.shownRows()
	folders := m.b.mounted()
	for i, r := range rows {
		if folders != nil && r.State != folderlist.Ignored {
			if f, err := folders.Folder(r.Folder); err == nil && f.Gone == "" {
				out[i].Path, out[i].Sealed = f.Path, folders.SealedBy(r.Folder) != ""
			}
		}
	}
	return out, nil
}

func (m *Manager) shownRows() ([]folderlist.Row, []Listed) {
	m.l.Lock()
	defer m.l.Unlock()
	out := make([]Listed, 0, len(m.l.Rows()))
	for _, r := range m.l.Rows() {
		l := Listed{Row: r}
		l.State, l.Reason = m.shown(r)
		out = append(out, l)
	}
	return slices.Clone(m.l.Rows()), out
}

func (m *Manager) checkTarget(target string) (string, error) {
	if !filepath.IsAbs(target) {
		return "", fmt.Errorf("%s: %w: not an absolute path", target, folderlist.ErrPlaceTaken)
	}
	if _, err := filepath.EvalSymlinks(filepath.Dir(filepath.Clean(target))); err != nil &&
		!errors.Is(err, fs.ErrPermission) {
		return "", fmt.Errorf("%s: %w: the folder it would be made in is not there", target, folderlist.ErrPlaceTaken)
	}
	target = folderlist.PlaceOf(target)
	if folderlist.Within(target, mounttable.Reached(m.l.MountPoint())) {
		return "", fmt.Errorf("%s: %w: it is inside the mount of the daemon", target, folderlist.ErrPlaceTaken)
	}
	for _, r := range m.l.RowsNow() {
		if folderlist.Within(target, r.Target) {
			return "", fmt.Errorf("%s: %w: it is inside the place of another binding, %s", target, folderlist.ErrPlaceTaken,
				r.Target)
		}
	}
	if _, err := folderlist.CheckPlace(target); err != nil && !errors.Is(err, fs.ErrPermission) {
		return "", err
	}
	return target, nil
}

func (m *Manager) appended(row folderlist.Row) error {
	m.l.Lock()
	defer m.l.Unlock()
	return m.l.Append(row)
}

func (m *Manager) removed(target string) error {
	m.l.Lock()
	defer m.l.Unlock()
	rows := slices.DeleteFunc(slices.Clone(m.l.Rows()), func(r folderlist.Row) bool { return r.Target == target })
	if err := m.l.Replace(rows); err != nil {
		return err
	}
	delete(m.b.told, target)
	return nil
}

func (m *Manager) addStream(path, target string, sealed bool) (Added, error) {
	id, err := m.folderAt(path)
	if err != nil {
		return "", err
	}
	target, err = m.checkTarget(target)
	if err != nil {
		return "", err
	}
	row := folderlist.Row{Folder: id, Target: target, State: folderlist.Pending}
	unseal, err := m.sealNew(id, sealed)
	if err != nil {
		return "", err
	}
	if m.bind.Ready() {
		row.State = folderlist.Bound
		f, err := m.b.mounted().Folder(id)
		if err == nil {
			err = m.bind.New(f, row)
		}
		if err != nil {
			unseal()
			return "", err
		}
	}
	if err := m.appended(row); err != nil {
		m.b.undoBind(target)
		unseal()
		return "", err
	}
	if row.State == folderlist.Pending {
		return AddedPending, nil
	}
	return AddedBound, nil
}
