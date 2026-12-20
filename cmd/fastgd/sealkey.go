package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/daemon"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/mountcommands"
)

func sealKeyCmd(args []string) error {
	cfg, err := loadConfig("seal-key", args, nil)
	if err != nil {
		return err
	}
	return writeSealKey(cfg.SealKey, mountcommands.Client{CacheDir: cfg.CacheDir, Places: cfg.Places}, os.Stdout)
}

type keyGiver interface {
	GiveKey(text string) error
}

func writeSealKey(path string, running keyGiver, w io.Writer) error {
	if err := daemon.NewSealKey(path); err != nil {
		return err
	}
	text, err := daemon.SealKeyText(path)
	if err != nil {
		return err
	}
	var told string
	switch err := running.GiveKey(text); {
	case errors.Is(err, mountcommands.ErrNotRunning):
		told = "the daemon is not running: it takes the key as it starts"
	case errors.Is(err, mountcommands.ErrKeyThere):
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("the running daemon has a key of sealed files already, and %s, the new one, "+
				"is not removed: %w", path, err)
		}
		return fmt.Errorf("the running daemon has a key of sealed files already, and %s no longer holds it: "+
			"put the file of its key back from its copy; no new key is made", path)
	case err != nil:
		told = fmt.Sprintf("the daemon did not take the key (%v): it takes it as it starts again, "+
			"sudo systemctl restart fastgd", err)
	default:
		told = "the running daemon took the key"
	}
	fmt.Fprintf(w, "the key of sealed files is in %s\n"+
		"keep a copy of it somewhere safe: without it the files sealed in Drive cannot be read by anyone\n%s\n",
		path, told)
	return nil
}
