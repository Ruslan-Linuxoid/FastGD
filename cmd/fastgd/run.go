package main

import (
	"flag"
	"strconv"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/daemon"
)

const writeUsage = "let the mount take writes and send them to Drive; without it, or the write key of the " +
	"config, the daemon only reads (the beta default), and --write=false holds it so whatever the config says"

func runCmd(args []string) error {
	cfg, runAs, err := runConfig(args)
	if err != nil {
		return err
	}
	return daemon.Run(cfg, runAs)
}

func runConfig(args []string) (*config.Config, string, error) {
	var runAs string
	var write *bool
	cfg, err := loadConfig("run", args, func(fl *flag.FlagSet) {
		fl.StringVar(&runAs, "user", "", "the user a start as root makes the daemon, with root left to the helper "+
			"that binds the folders of the list")
		fl.BoolFunc("write", writeUsage, func(s string) error {
			v, err := strconv.ParseBool(s)
			write = &v
			return err
		})
	})
	if err != nil {
		return nil, "", err
	}
	if write != nil {

		cfg.Write = *write
	}
	return cfg, runAs, nil
}
