package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/clock"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/daemon"
)

const (
	noSignIn = "sign-in:      none yet: run fastgd"
	noOwner  = "owner:        none yet: run fastgd"
)

func statusCmd(args []string) error {
	cfg, err := loadConfig("status", args, nil)
	if err != nil {
		return err
	}
	now := clock.Real{}.Now()
	st, err := daemon.ReadStatus(cfg.CacheDir, now)
	if _, serr := os.Stat(cfg.TokenFile); err != nil && errors.Is(serr, fs.ErrNotExist) {

		fmt.Fprintln(os.Stdout, noSignIn)
		return nil
	}
	if !cfg.HasOwner {

		fmt.Fprintln(os.Stdout, noOwner)
		return nil
	}
	if err != nil {
		return err
	}
	held, err := daemon.CacheHeld(cfg.CacheDir)
	if err != nil {
		return err
	}
	printStatus(os.Stdout, st, daemon.StateCopies(cfg.CacheDir), held, cfg.CacheSize, now)
	printBindingNotes(os.Stdout, cfg.CacheDir)
	printSealMarks(os.Stdout, st, daemon.OwnApp(cfg))
	return nil
}

func printBindingNotes(w io.Writer, dir string) {
	rows, err := daemon.LinkedFolders(dir)
	if err != nil {
		fmt.Fprintf(w, "bindings:     %s\n", plain(err.Error()))
	}
	printIgnored(w, rows)
	printSwitching(w, rows)
}

func printSwitching(w io.Writer, rows []daemon.LinkedFolder) {
	for _, r := range rows {
		if !r.ToStream && r.Step == "" {
			continue
		}
		what := "changes its mode"
		if r.ToStream {
			what = "turns from " + r.Mode.Name() + " to stream"
		}
		if r.Step != "" {
			what += ": " + r.Step
		}
		fmt.Fprintf(w, "binding:      %s %s\n", plain(r.Target), plain(what))
	}
}

func printIgnored(w io.Writer, rows []daemon.LinkedFolder) {
	for _, r := range rows {
		if r.State == daemon.FolderIgnored {
			fmt.Fprintf(w, "binding:      %s is ignored, its folder is %s\n", plain(r.Target), plain(r.Reason))
		}
	}
}

func when(t time.Time) string { return t.Local().Format(time.DateTime) }

func printStatus(w io.Writer, st daemon.Status, copies int, held, size int64, now time.Time) {
	printNotices(w, st, copies)
	printUsage(w, st, held, size, now)
	printFailingOps(w, st)
}

func printNotices(w io.Writer, st daemon.Status, copies int) {
	if st.ReadOnly {
		fmt.Fprintln(w, "mode:         read-only (beta default; start with --write to allow changes)")
	} else {
		fmt.Fprintln(w, "mode:         writable")
	}
	fmt.Fprintf(w, "dirty files:  %d, %s\n", st.DirtyFiles, bytesText(st.DirtyBytes))
	held := ""
	if st.ReadOnly && st.Waiting > 0 {
		held = ", held until a start with --write"
	}
	fmt.Fprintf(w, "waiting:      %d operations for Drive%s\n", st.Waiting, held)
	fmt.Fprintf(w, "lost & found: %d in %q\n", st.LostFiles, daemon.LostName)
	if !st.Discarded.IsZero() {
		fmt.Fprintf(w, "state:        set aside as not to be trusted at %s, the copy is kept in %s\n", when(st.Discarded),
			plain(st.DiscardedWhat))
	}
	if copies > 0 {
		fmt.Fprintf(w, "state copies: %d of states set aside lie in the cache directory\n", copies)
	}
	if !st.Undone.IsZero() {
		fmt.Fprintf(w, "undone:       %s, Drive did not take %s\n", when(st.Undone), plain(st.UndoneWhat))
	}
	if st.UploadsRefused != "" {
		fmt.Fprintf(w, "uploads:      refused, writes of content get a read-only error: %s\n", st.UploadsRefused)
	}
	if !st.LoginNeeded.IsZero() {
		fmt.Fprintf(w, "sign-in:      refused since %s: run fastgd; changes made here wait\n",
			when(st.LoginNeeded))
	}
}

const byCacheSize = "cache_size"

var limitCauses = map[string]string{
	byCacheSize: byCacheSize,
	"disk":      "the room on the disk of the cache",
}

func printUsage(w io.Writer, st daemon.Status, held, size int64, now time.Time) {
	limit, by := st.CacheLimit, cmp.Or(limitCauses[st.CacheLimitBy], st.CacheLimitBy)
	if st.CacheLimitBy == "" {
		limit, by = size, byCacheSize
	}
	if by == byCacheSize && limit == 0 {
		fmt.Fprintf(w, "cache:        %s, its limit not worked out yet\n", bytesText(held))
	} else {
		fmt.Fprintf(w, "cache:        %s of %s, set by %s\n", bytesText(held), bytesText(limit), by)
	}
	if st.LastPoll.IsZero() {
		fmt.Fprintln(w, "last poll:    never")
	} else {
		fmt.Fprintf(w, "last poll:    %s, %s ago\n", when(st.LastPoll), now.Sub(st.LastPoll).Round(time.Second))
	}
	fmt.Fprintf(w, "downloaded:   %s in 24 h, %.1f%% of the project's free %s\n",
		bytesText(st.DayBytes), percent(st.DayBytes, daemon.FreeBytesPerDay), bytesText(daemon.FreeBytesPerDay))
	fmt.Fprintf(w, "quota units:  %d in 24 h, %.1f%% of the project's free %d\n",
		st.DayUnits, percent(st.DayUnits, daemon.FreeUnitsPerDay), daemon.FreeUnitsPerDay)
	if st.DownloadRefused.IsZero() {
		fmt.Fprintln(w, "download:     never refused by the download quota")
	} else {
		fmt.Fprintf(w, "download:     refused by the download quota at %s: %s\n",
			when(st.DownloadRefused), plain(st.RefusedPath))
	}
	if !st.SealRefused.IsZero() {
		fmt.Fprintf(w, "no seal key:  the key of sealed files is not there, so they read as EIO "+
			"and wait to go to Drive; last at %s: %s\n", when(st.SealRefused), plain(st.SealedPath))
	}
	if st.SealLeft > 0 {
		fmt.Fprintf(w, "sealing:      %d files go to Drive anew, sealed or open as their folder now asks\n", st.SealLeft)
	}
	if len(st.CannotSeal) > 0 {
		fmt.Fprintf(w, "not sealed:   error: %d files of folders marked to seal stay open in Drive, "+
			"as you may not edit them: %s\n", len(st.CannotSeal), plain(strings.Join(st.CannotSeal, ", ")))
	}
	if !st.AbuseRefused.IsZero() {
		fmt.Fprintf(w,
			"flagged:      Drive gives the content of a file it flagged as abusive to its owner alone, refused at %s: %s\n",
			when(st.AbuseRefused), plain(st.AbusivePath))
	}
}

func printFailingOps(w io.Writer, st daemon.Status) {
	if len(st.Failing) == 0 {
		fmt.Fprintln(w, "failing:      none")
		return
	}
	fmt.Fprintf(w, "failing:      %d\n", len(st.Failing))
	for _, f := range st.Failing {

		next := "now"
		if !f.NextTry.IsZero() {
			next = "at " + when(f.NextTry)
		}
		fmt.Fprintf(w, "  %s\n    attempt %d, next %s: %s\n",
			plain(f.Path), f.Attempts, next, plain(f.LastError))
	}
}

func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return '?'
		}
		return r
	}, s)
}

func percent(n, of int64) float64 { return float64(n) * 100 / float64(of) }

func bytesText(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	v, suffix := float64(n), "KMGTPE"
	i := -1
	for v >= unit && i < len(suffix)-1 {
		v /= unit
		i++
	}
	return fmt.Sprintf("%.1f %ciB", v, suffix[i])
}
