package modeswitch

import (
	"path/filepath"
	"sync"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
)

type Binder interface {
	Bind(source, target string) error
	BindOver(source, target string) error
	Unbind(target string) error
}

type Mounts interface {
	IsOurs(dir string) bool
}

type Binding struct {
	l *folderlist.List

	helper Binder
	mounts Mounts
	mu     sync.Mutex

	roots map[string]string
}

func NewBinding(l *folderlist.List, helper Binder, mounts Mounts) *Binding {
	return &Binding{l: l, helper: helper, mounts: mounts, roots: map[string]string{}}
}

func (b *Binding) Ready() bool { return b.helper != nil }

func (b *Binding) Ours(target string) bool { return b.mounts.IsOurs(target) }

func (b *Binding) New(f folderlist.Folder, row folderlist.Row) error {
	if f.Ino == 0 {

		return nil
	}
	return b.At(b.l.Source(f), row)
}

func (b *Binding) At(source string, row folderlist.Row) error {
	bind := b.helper.Bind
	if row.Over {
		bind = b.helper.BindOver
	}
	if err := bind(source, row.Target); err != nil {
		return err
	}
	rel, err := filepath.Rel(b.l.MountPoint(), source)
	b.mu.Lock()
	defer b.mu.Unlock()
	if err == nil {
		b.roots[row.Target] = filepath.Join("/", rel)
	}
	return nil
}

func (b *Binding) BoundFrom(target string) (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	root, ok := b.roots[target]
	return root, ok
}

func (b *Binding) Unbind(target string) error {
	if b.helper == nil || !b.mounts.IsOurs(target) {
		return nil
	}
	if err := b.helper.Unbind(target); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.roots, target)
	return nil
}

func (b *Binding) Close() {
	if c, ok := b.helper.(interface{ Close() error }); ok {
		_ = c.Close()
	}
}
