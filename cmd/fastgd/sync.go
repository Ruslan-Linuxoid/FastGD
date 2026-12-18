package main

import (
	"fmt"
	"io"
	"os"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/daemon"
	"github.com/Ruslan-Linuxoid/FastGD/internal/folders/mountcommands"
)

func syncCmd(args []string) error {
	cfg, err := loadConfig("sync", args, nil)
	if err != nil {
		return err
	}
	left, err := mountcommands.Client{CacheDir: cfg.CacheDir}.Sync()
	if err != nil {
		return err
	}
	if left == 0 {
		fmt.Fprintln(os.Stdout, "everything is in Drive")
		return nil
	}

	if st, err := daemon.ReadStatus(cfg.CacheDir, clock.Real{}.Now()); err == nil {
		printFailing(os.Stdout, st)
	}
	return fmt.Errorf("operations left that Drive did not take: %d; fastgd status tells more", left)
}

func printFailing(w io.Writer, st daemon.Status) {
	for _, f := range st.Failing {
		fmt.Fprintf(w, "%s: %s\n", plain(f.Path), plain(f.LastError))
	}
}
