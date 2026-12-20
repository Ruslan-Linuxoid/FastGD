package encryption

import (
	"context"
	"errors"
	"fmt"
	"github.com/Ruslan-Linuxoid/FastGD/internal/store/statekeys"
	"slices"
	"strconv"
	"strings"
)

func (p *Policy) Switch(ctx context.Context, drive drive, id string, on bool) error {
	if p.ownApp {
		return errOwnApp
	}
	if p.key.Load() == nil {

		return fmt.Errorf("%w: %w", errSealNoKey, p.keyErr)
	}
	if err := p.allSwitchable(id, on); err != nil {
		return err
	}

	ids := p.Switching()
	noted := !slices.Contains(ids, id)
	if noted {
		if err := p.store.SetState(statekeys.SealSwitch, strings.Join(append(ids, id), "\n")); err != nil {
			return err
		}
	}
	var err error
	if on {
		err = p.set(ctx, drive, id, true)
	} else {
		err = p.unmark(ctx, drive, id)
	}
	if err != nil && noted {
		p.unnote(id)
	}
	return err
}

func (p *Policy) unnote(id string) {
	left := slices.DeleteFunc(p.Switching(), func(s string) bool { return s == id })
	if err := p.store.SetState(statekeys.SealSwitch, strings.Join(left, "\n")); err != nil {
		p.log.Warn("take a folder whose mark did not change off the folders whose files go to Drive anew", "err", err)
	}
}

var (
	errCannotSeal = errors.New("the folder holds files you may not edit, which cannot be sealed, " +
		"so nothing is sealed")
	errCannotOpen = errors.New("the folder holds sealed files you may not edit, which cannot be opened, " +
		"so nothing is opened")
)

const namedCannotSeal = 20

func (p *Policy) allSwitchable(id string, on bool) error {
	why := errCannotOpen
	if on {
		if err := p.myFolder(id); err != nil {
			return err
		}
		why = errCannotSeal
	}
	ids, err := mayNotEditBelow(p.store.Read(), id, !on)
	if err == nil && !on {
		ids = p.opened(id, ids)
	}
	if err != nil || len(ids) == 0 {
		return err
	}
	paths := make([]string, 0, namedCannotSeal+1)
	for _, c := range ids[:min(len(ids), namedCannotSeal)] {
		path, err := p.store.Path(c)
		if err != nil {
			path = c
		}
		paths = append(paths, path)
	}
	if more := len(ids) - namedCannotSeal; more > 0 {
		paths = append(paths, fmt.Sprintf("and %d more", more))
	}
	return fmt.Errorf("%w: %s", why, strings.Join(paths, ", "))
}

func (p *Policy) opened(id string, ids []string) []string {
	others := slices.DeleteFunc(p.Marked(), func(m string) bool { return m == id })
	return slices.DeleteFunc(ids, func(c string) bool {
		it, err := p.store.ByID(c)
		return err == nil && nearest(p.store, it.Parent, others) != ""
	})
}

func (p *Policy) Switching() []string { return lines(p.store, statekeys.SealSwitch) }

func (p *Policy) KeepSwitching(left []string, total int) {
	if err := p.store.SetState(statekeys.SealLeft, strconv.Itoa(total)); err != nil {
		p.log.Warn("keep how many files go to Drive anew", "err", err)
	}
	if err := p.store.SetState(statekeys.SealSwitch, strings.Join(left, "\n")); err != nil {
		p.log.Warn("keep the folders whose files go to Drive anew", "err", err)
	}
}
