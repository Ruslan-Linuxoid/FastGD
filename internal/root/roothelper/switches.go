package roothelper

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/root/rootfiles"
)

const (
	stepLen    = 16
	switchList = "list"
	switchStep = "step"
	switchDone = "done"
)

type switchRequest struct {
	Op     string          `json:"op"`
	Target string          `json:"target,omitempty"`
	Step   string          `json:"step,omitempty"`
	To     folderlist.Mode `json:"to,omitempty"`
}

func answerJournal(j rootfiles.Journal, req switchRequest) (reply, error) {
	if j.Places == "" {
		return reply{}, errors.New("the helper keeps no journal of the changes of mode")
	}
	target := folderlist.PlaceOf(req.Target)
	switch req.Op {
	case switchList:
		list, err := j.List()
		return reply{Switches: list}, err
	case switchStep:

		if req.Step == "" || len(req.Step) > stepLen || strings.Trim(req.Step, "abcdefghijklmnopqrstuvwxyz") != "" {
			return reply{}, fmt.Errorf("%q is no step of a change of mode", req.Step)
		}
		return reply{}, j.Note(target, req.Step)
	case switchDone:
		return reply{}, j.End(target, req.To)
	}
	return reply{}, fmt.Errorf("unknown request of the journal %q", req.Op)
}

func streamBound(log *slog.Logger, places, target string) {
	if places == "" {
		return
	}
	j := rootfiles.Journal{Path: rootfiles.JournalOf(places), Places: places}
	err := j.End(folderlist.PlaceOf(target), folderlist.Stream)
	if err != nil && !errors.Is(err, rootfiles.ErrNoSwitch) {
		log.Warn("end the change of a place into a stream", "at", target, "err", err)
	}
}
