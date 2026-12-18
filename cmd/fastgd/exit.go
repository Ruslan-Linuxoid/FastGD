package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
)

type usageError struct {
	err  error
	told bool
}

func (u usageError) Error() string { return u.err.Error() }

func (u usageError) Unwrap() error { return u.err }

func badUsage(err error) error { return usageError{err: err} }

func parseFlags(fl *flag.FlagSet, args []string) error {
	err := fl.Parse(args)
	if err == nil || errors.Is(err, flag.ErrHelp) {
		return err
	}
	return usageError{err: err, told: true}
}

func exitCode(name string, err error, w io.Writer) int {
	var u usageError
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
		return 0
	case errors.As(err, &u) && u.told:
		return exitUsage
	}
	fmt.Fprintf(w, "fastgd %s: %v\n", name, err)
	if errors.As(err, &u) {
		return exitUsage
	}
	return 1
}
