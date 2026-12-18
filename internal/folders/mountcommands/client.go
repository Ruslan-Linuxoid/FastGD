package mountcommands

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/linkedfolders"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/modeswitch"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
)

func (c Client) Change(req Ask, w io.Writer) error {
	switch req.Op {
	case OpRemove:
		err := c.tell(req, w)
		return errors.Join(err, rootfiles.WithdrawPlace(c.Places, req.Target),
			rootfiles.DropSwitch(c.Places, req.Target))
	case OpMode:
		return c.changeMode(req, w)
	case OpSeal, OpUnseal:
		return c.tell(req, w)
	case OpAdd:
		return c.add(req, w)
	}
	return fmt.Errorf("no mount command changes the list by %q", req.Op)
}

func (c Client) add(req Ask, w io.Writer) error {
	mode, err := modeswitch.ModeOfNew(req.Mode)
	if err != nil {
		return err
	}
	place := rootfiles.Place{Target: req.Target, Mode: mode}
	added, err := rootfiles.ApprovePlace(c.Places, place)
	if err != nil {
		return err
	}
	err = c.tell(req, w)
	if err != nil && added && !errors.Is(err, ErrNoAnswer) {
		err = errors.Join(err, rootfiles.UnapprovePlace(c.Places, place))
	}
	return err
}

const modeWait = time.Second

func (c Client) changeMode(req Ask, w io.Writer) error {
	mode, err := modeswitch.ModeOf(req.Mode)
	if err != nil {
		return err
	}
	old, err := c.rowOf(req.Target)
	if err != nil {
		return err
	}
	if old.Mode == mode && !old.ToStream {
		return c.tell(req, w)
	}
	b, err := c.begin(old, mode)
	if err != nil {
		return err
	}
	return c.take(req, b, w)
}

type begun struct {
	place rootfiles.Place
	added bool
	was   rootfiles.Switch
	had   bool
}

func (c Client) begin(old linkedfolders.Listed, mode folderlist.Mode) (begun, error) {
	b := begun{place: rootfiles.Place{Target: old.Target, Mode: mode}}
	var err error
	b.added, b.was, b.had, err = rootfiles.ApproveAndBegin(c.Places,
		rootfiles.Switch{Target: old.Target, From: old.Mode, To: mode})
	if err != nil {
		err = errors.Join(err, c.undo(b))
	}
	return b, err
}

func (c Client) take(req Ask, b begun, w io.Writer) error {
	err := c.tell(req, w)
	switch {
	case errors.Is(err, ErrNoAnswer):
		return err
	case err != nil:
		return errors.Join(err, c.undo(b))
	case b.place.Mode == folderlist.Stream:
		return c.waitStream(req.Target, w)
	}
	return nil
}

func (c Client) undo(b begun) error {
	var errs []error
	if b.added {
		errs = append(errs, rootfiles.UnapprovePlace(c.Places, b.place))
	}
	if b.had {
		_, _, err := rootfiles.BeginSwitch(c.Places, b.was)
		return errors.Join(append(errs, err)...)
	}
	return errors.Join(append(errs, rootfiles.DropSwitch(c.Places, b.place.Target))...)
}

func (c Client) waitStream(target string, w io.Writer) error {
	fmt.Fprintln(w, "waiting for what the place holds for Drive to reach it, and for the place to empty; "+
		"a stop of this command leaves the switch going")
	step := ""
	for {
		r, err := c.rowOf(target)
		if err != nil {
			return err
		}
		if r.Mode == folderlist.Stream && !r.ToStream {
			fmt.Fprintln(w, "bound")
			return nil
		}
		if r.Step != step && r.Step != "" {
			step = r.Step
			fmt.Fprintln(w, step)
		}
		clock.Real{}.Sleep(modeWait)
	}
}

func (c Client) rowOf(target string) (linkedfolders.Listed, error) {
	rows, err := c.List()
	if err != nil {
		return linkedfolders.Listed{}, err
	}
	for _, r := range rows {
		if folderlist.AtPlace(r.Target, target) {
			return r, nil
		}
	}
	return linkedfolders.Listed{}, fmt.Errorf("%s is not in the list", target)
}

func (c Client) List() ([]linkedfolders.Listed, error) {
	text, err := c.send(Ask{Op: OpList})
	if err != nil {
		return nil, err
	}
	var rows []linkedfolders.Listed
	err = json.Unmarshal([]byte(text), &rows)
	return rows, err
}

func (c Client) tell(req Ask, w io.Writer) error {
	text, err := c.send(req)
	if err != nil {
		return err
	}
	fmt.Fprintln(w, text)
	return nil
}

func (c Client) send(req Ask) (string, error) {
	data, err := json.Marshal(req)
	if err != nil {
		return "", err
	}
	var got string
	if req.Op == OpList {
		got, err = ask(Socket(c.CacheDir), mountRequest+string(data), cmp.Or(c.Wait, AnswerWait))
	} else {

		got, err = c.whileAnswering(func() (string, error) { return ask(Socket(c.CacheDir), mountRequest+string(data), 0) })
	}
	if err != nil {
		return "", err
	}
	text, ok := strings.CutPrefix(got, "ok ")
	if !ok {
		return "", fmt.Errorf("the daemon answered: %s", strings.TrimPrefix(got, "error "))
	}
	return text, nil
}
