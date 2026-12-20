package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/daemon"
)

var errNoKeyForAuth = errors.New("this build of FastGD carries no key of the app FastGD: pass -client-id, the JSON " +
	"of an OAuth client of your own of the type Desktop app; the README tells how to make one, under \"Your own key\"")

func authCmd(args []string) error {
	fl := flag.NewFlagSet("auth", flag.ContinueOnError)
	clientID := fl.String("client-id", "", "the JSON of an OAuth client of the type Desktop app; "+
		"without it the key of the app FastGD the build carries")
	token := fl.String("token", "", "the token file to write, instead of giving the sign-in to the service")
	listen := fl.String("listen", "127.0.0.1:0", "where the redirect of the sign-in is served")
	fl.String("config", defaultConfig, "the config file of the service, which a sign-in without -token goes to")
	if err := parseFlags(fl, args); err != nil {
		return err
	}
	if *token == "" {

		return setupCmd(args)
	}
	if fl.NArg() > 0 {
		return badUsage(fmt.Errorf("auth takes no arguments, and got %q", fl.Args()))
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	in, err := daemon.SignIn(ctx, *clientID, *token, *listen, os.Stdout, nil)
	if errors.Is(err, daemon.ErrNoAppClient) {
		return errNoKeyForAuth
	}
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stdout, "the token is in", *token)
	if in.EmailErr != nil {

		fmt.Fprintf(os.Stderr, "fastgd auth: warning: Drive did not tell the email of the account, "+
			"so there is no %s: %v\n", in.EmailFile, in.EmailErr)
		return nil
	}
	fmt.Fprintln(os.Stdout, "the email of the account,", in.Email+", is in", in.EmailFile)
	return nil
}
