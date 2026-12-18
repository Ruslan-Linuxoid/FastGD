package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/mountcommands"
)

const mountUsage = `usage:
  sudo fastgd mount add [--config file] [--mode stream|download|backup|mirror] [--seal] <folder> <place>
  fastgd mount list [--config file]
  sudo fastgd mount remove [--config file] <place>
  sudo fastgd mount mode [--config file] <place> stream|download|backup|mirror
  sudo fastgd mount seal|unseal [--config file] <place>
  sudo fastgd mount seal|unseal [--config file] --drive`

var errNotRoot = errors.New("mount add, remove, mode, seal and unseal are root's, who approves the places: " +
	"run them with sudo")

func mountCmd(args []string) error {
	if len(args) == 0 {
		return badUsage(errors.New(mountUsage))
	}
	var o mountOpts
	cfgPath, rest, err := parseConfigFlags("mount "+args[0], args[1:], o.flags(args[0]))
	if err != nil {
		return err
	}
	ask := mountAskOf
	if o.drive {
		ask = driveAsk
	}
	req, err := ask(args[0], rest)
	if err != nil {
		return err
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	if req.Op == mountcommands.OpAdd {
		req.Mode, req.Sealed = o.mode, o.sealed
	}
	daemon := mountcommands.Client{CacheDir: cfg.CacheDir, Places: cfg.Places}
	if req.Op == mountcommands.OpList {
		rows, err := daemon.List()
		if err != nil {
			return err
		}
		printBindings(os.Stdout, rows)
		return nil
	}
	if os.Geteuid() != 0 {
		return errNotRoot
	}
	return daemon.Change(req, os.Stdout)
}

var oneArg = map[string]bool{mountcommands.OpRemove: true, mountcommands.OpSeal: true, mountcommands.OpUnseal: true}

func mountAskOf(op string, rest []string) (mountcommands.Ask, error) {
	req := mountcommands.Ask{Op: op}
	switch {
	case op == mountcommands.OpAdd && len(rest) == 2:
		req.Path, req.Target = rest[0], rest[1]
	case oneArg[op] && len(rest) == 1:
		req.Target = rest[0]
	case op == mountcommands.OpMode && len(rest) == 2:
		req.Target, req.Mode = rest[0], rest[1]
	case op == mountcommands.OpList && len(rest) == 0:
		return req, nil
	default:
		return mountcommands.Ask{}, badUsage(errors.New(mountUsage))
	}

	var err error
	req.Target, err = filepath.Abs(req.Target)
	return req, err
}

func printBindings(w io.Writer, rows []mountcommands.Listed) {
	for _, r := range rows {
		folder := "/" + r.Path
		if r.Path == "" && r.State == mountcommands.Ignored {
			folder = "-"
		}
		state := string(r.State)
		if r.Reason != "" {
			state += ": " + r.Reason
		}
		mode := r.Mode.Name()
		if r.ToStream {
			mode += " to stream"
		}
		if r.Step != "" {
			mode += " (" + r.Step + ")"
		}
		if r.Sealed {
			mode += ", sealed"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", plain(r.Target), plain(folder), plain(mode), plain(state))
	}
}
