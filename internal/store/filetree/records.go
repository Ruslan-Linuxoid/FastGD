package filetree

import (
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/database"

	"github.com/Ruslan-Linuxoid/FastGD/internal/store/stored"
)

func (t Tree) Visible() database.Visible { return t.s.Visible() }

func (t Tree) ByID(id string) (stored.Item, error) { return t.s.ByID(id) }

func (t Tree) ByIno(ino stored.Ino) (stored.Item, error) { return t.s.ByIno(ino) }

func (t Tree) ShownNameOf(it stored.Item) (string, error) { return t.s.ShownNameOf(it) }

func (t Tree) SiblingNames(parent, base string) ([]string, error) {
	return t.s.SiblingNames(parent, base)
}
