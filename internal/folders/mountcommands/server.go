package mountcommands

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/folderlist"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/linkedfolders"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/modeswitch"
)

type Binder interface {
	Add(ctx context.Context, path, target string, mode folderlist.Mode, sealed bool) (linkedfolders.Added, error)
	Remove(ctx context.Context, target string) error
	List(ctx context.Context) ([]linkedfolders.Listed, error)
	SetMode(ctx context.Context, target string, mode folderlist.Mode) (string, error)
	SetSealed(ctx context.Context, target string, on bool) error
	SetDriveSealed(on bool) error
}

type Listed = linkedfolders.Listed

const Ignored = folderlist.Ignored

const mountRequest = "mount "

const (
	OpAdd    = "add"
	OpRemove = "remove"
	OpList   = "list"
	OpMode   = "mode"
	OpSeal   = "seal"
	OpUnseal = "unseal"
)

type Ask struct {
	Op     string `json:"op"`
	Path   string `json:"path,omitempty"`
	Target string `json:"target,omitempty"`

	Mode string `json:"mode,omitempty"`

	Sealed bool `json:"sealed,omitempty"`

	Drive bool `json:"drive,omitempty"`
}

func answerMount(ctx context.Context, b Binder, body string, log *slog.Logger) string {
	var req Ask
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		return "error " + err.Error()
	}
	if b == nil {
		return "error the daemon keeps no bindings"
	}
	switch req.Op {
	case OpAdd:
		return answerAdd(ctx, b, req, log)
	case OpRemove:
		if err := b.Remove(ctx, req.Target); err != nil {
			return "error " + err.Error()
		}
		log.Info("a binding was removed", "at", req.Target)
		return "ok removed"
	case OpMode:
		return answerMode(ctx, b, req, log)
	case OpSeal, OpUnseal:
		return answerSeal(ctx, b, req, log)
	case OpList:
		return answerList(ctx, b)
	}
	return fmt.Sprintf("error unknown mount command %q", req.Op)
}

func answerList(ctx context.Context, b Binder) string {
	rows, err := b.List(ctx)
	if err != nil {
		return "error " + err.Error()
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return "error " + err.Error()
	}
	return "ok " + string(data)
}

func answerSeal(ctx context.Context, b Binder, req Ask, log *slog.Logger) string {
	on := req.Op == OpSeal
	if req.Drive {
		if err := b.SetDriveSealed(on); err != nil {
			return "error " + err.Error()
		}
		log.Info("the seal of the whole of My Drive was changed", "sealed", on)
		return "ok " + req.Op + "ed My Drive: the files go to Drive anew in the background, " +
			"and status tells how many are left"
	}
	if err := b.SetSealed(ctx, req.Target, on); err != nil {
		return "error " + err.Error()
	}
	log.Info("the seal of a binding was changed", "at", req.Target, "sealed", on)
	return "ok " + req.Op + "ed: the files go to Drive anew in the background, and status tells how many are left"
}

func answerAdd(ctx context.Context, b Binder, req Ask, log *slog.Logger) string {
	mode, err := modeswitch.ModeOfNew(req.Mode)
	if err != nil {
		return "error " + err.Error()
	}
	added, err := b.Add(ctx, req.Path, req.Target, mode, req.Sealed)
	if err != nil {
		return "error " + err.Error()
	}
	log.Info("a binding was added", "folder", req.Path, "at", req.Target, "mode", mode.Name())
	return "ok " + string(added)
}

func answerMode(ctx context.Context, b Binder, req Ask, log *slog.Logger) string {
	mode, err := modeswitch.ModeOf(req.Mode)
	if err != nil {
		return "error " + err.Error()
	}
	text, err := b.SetMode(ctx, req.Target, mode)
	if err != nil {
		return "error " + err.Error()
	}
	log.Info("the mode of a binding was changed", "at", req.Target, "mode", mode.Name())
	return "ok " + text
}
