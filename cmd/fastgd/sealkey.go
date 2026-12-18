package main

import (
	"fmt"
	"io"
	"os"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/daemon"
)

func sealKeyCmd(args []string) error {
	cfg, err := loadConfig("seal-key", args, nil)
	if err != nil {
		return err
	}
	return writeSealKey(cfg.SealKey, os.Stdout)
}

func writeSealKey(path string, w io.Writer) error {
	if err := daemon.NewSealKey(path); err != nil {
		return err
	}
	fmt.Fprintf(w, "the key of sealed files is in %s\n"+
		"keep a copy of it somewhere safe: without it the files sealed in Drive cannot be read by anyone\n", path)
	return nil
}
