package main

import (
	"errors"
	"flag"

	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/mountcommands"
)

func driveAsk(op string, rest []string) (mountcommands.Ask, error) {
	if len(rest) != 0 {
		return mountcommands.Ask{}, badUsage(errors.New(mountUsage))
	}
	return mountcommands.Ask{Op: op, Drive: true}, nil
}

type mountOpts struct {
	mode          string
	sealed, drive bool
}

func (o *mountOpts) flags(op string) func(*flag.FlagSet) {
	switch op {
	case mountcommands.OpSeal, mountcommands.OpUnseal:
		return func(fl *flag.FlagSet) {
			fl.BoolVar(&o.drive, "drive", false, "the whole of My Drive, every binding in it among it")
		}
	case mountcommands.OpAdd:
		return func(fl *flag.FlagSet) {
			fl.BoolVar(&o.sealed, "seal", false, "seal what is written into the folder in Drive with the key of the "+
				"config; the folder is an empty one of My Drive")
			fl.StringVar(&o.mode, "mode", "stream", "stream: the folder of the mount is bound to the place; "+
				"download: a copy of it is kept there, which follows Drive; "+
				"backup: the folder there is kept backed up in Drive; "+
				"mirror: a copy of it is kept there, which goes both ways")
		}
	}
	return nil
}
