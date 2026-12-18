package linkedfolders

import (
	"context"

	"github.com/Ruslan-Linuxoid/FastGD/internal/root/roothelper"
)

func (m *Manager) Tick(ctx context.Context) { m.b.Tick(ctx) }

func (m *Manager) RefuseCopy(target string) {
	m.copies.Failed(target, "watch", "watch the place of a backup",
		roothelper.Refusal("the place is not approved by root", roothelper.CodeNotApproved))
}
