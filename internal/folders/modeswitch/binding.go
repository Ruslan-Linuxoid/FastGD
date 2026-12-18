package modeswitch

import (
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
}

func NewBinding(l *folderlist.List, helper Binder, mounts Mounts) *Binding {
	return &Binding{l: l, helper: helper, mounts: mounts}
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
	if row.Over {
		return b.helper.BindOver(source, row.Target)
	}
	return b.helper.Bind(source, row.Target)
}

func (b *Binding) Unbind(target string) error {
	if b.helper == nil || !b.mounts.IsOurs(target) {
		return nil
	}
	return b.helper.Unbind(target)
}

func (b *Binding) Close() {
	if c, ok := b.helper.(interface{ Close() error }); ok {
		_ = c.Close()
	}
}
