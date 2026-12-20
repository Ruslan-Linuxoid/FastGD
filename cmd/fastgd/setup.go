package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	osuser "os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/daemon"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/durable"
)

var errRootWithoutSudo = errors.New("run fastgd as your own user, not as root: the mount is yours, " +
	"and fastgd asks sudo for what needs root")

const takeSignInCmd = "take-sign-in"

type user struct {
	uid, gid   uint32
	name, home string
}

func setupCmd(args []string) error {
	fl := flag.NewFlagSet("fastgd", flag.ContinueOnError)
	cfgPath := fl.String("config", defaultConfig, "the config file of the service")
	tokenFrom := fl.String("token", "", "a token file fastgd auth -token wrote, taken instead of a sign-in "+
		"in a browser")
	clientID := fl.String("client-id", "", "the JSON of an OAuth client of the type Desktop app; "+
		"without it the key of the app FastGD the build carries")
	listen := fl.String("listen", "127.0.0.1:0", "where the redirect of the sign-in is served")
	if err := parseFlags(fl, args); err != nil {
		return err
	}
	if fl.NArg() > 0 {
		return badUsage(fmt.Errorf("fastgd takes no arguments, and got %q", fl.Args()))
	}
	who, err := caller(os.Geteuid(), os.Getuid(), os.Getgid(), os.Getenv, homeOf)
	if err != nil {
		return err
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if statusOnly(*tokenFrom, cfg, func() bool { return signedIn(cfg, *cfgPath, os.Stdout) }) {
		return nil
	}
	tmp, err := os.MkdirTemp("", "fastgd-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	token := filepath.Join(tmp, "token.json")
	if err := signInTo(ctx, token, *tokenFrom, *clientID, *listen, who); err != nil {
		return err
	}
	if err := handOver(*cfgPath, token, who); err != nil {
		return err
	}

	if cfg, err = config.Load(*cfgPath); err != nil {
		return err
	}
	return awaitMount(ctx, cfg, daemon.EmailOf(token), os.Stdout)
}

func caller(euid, uid, gid int, getenv func(string) string, homes func(string) (string, error)) (user, error) {
	if euid != 0 {
		home := getenv("HOME")
		if home == "" {
			return user{}, errNoHome
		}
		return user{uid: uint32(uid), gid: uint32(gid), home: home}, nil
	}
	u, errU := strconv.ParseUint(getenv("SUDO_UID"), 10, 32)
	g, errG := strconv.ParseUint(getenv("SUDO_GID"), 10, 32)
	if errU != nil || errG != nil || u == 0 {
		return user{}, errRootWithoutSudo
	}
	name := getenv("SUDO_USER")
	home, err := homes(name)
	if err != nil {
		return user{}, fmt.Errorf("the home of %s, sudo's user, holds the mount: %w", name, err)
	}
	return user{uid: uint32(u), gid: uint32(g), name: name, home: home}, nil
}

var errNoHome = errors.New("HOME is not set, and the mount goes into the home folder: set HOME")

func homeOf(name string) (string, error) {
	u, err := osuser.Lookup(name)
	if err != nil {
		return "", err
	}
	return u.HomeDir, nil
}

func statusOnly(tokenFrom string, cfg *config.Config, signedIn func() bool) bool {
	return tokenFrom == "" && cfg.HasOwner && signedIn()
}

func signedIn(cfg *config.Config, cfgPath string, w io.Writer) bool {
	if _, err := os.Stat(cfg.TokenFile); err != nil {
		return false
	}
	var out bytes.Buffer
	if err := runStatus(cfg, cfgPath, &out); err != nil {
		fmt.Fprintf(w, "fastgd: the status of the service: %v\n", err)
	}
	_, _ = w.Write(out.Bytes())
	return !strings.Contains(out.String(), "sign-in:      refused")
}

func runStatus(cfg *config.Config, cfgPath string, w io.Writer) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}

	cmd := exec.CommandContext(context.Background(), self, "status", "-config", cfgPath)
	if os.Geteuid() != 0 {
		owner := "fastgd"
		if fi, err := os.Stat(filepath.Dir(cfg.TokenFile)); err == nil {

			owner = "#" + strconv.FormatUint(uint64(fi.Sys().(*syscall.Stat_t).Uid), 10)
		}

		cmd = exec.CommandContext(context.Background(), "sudo", "-u", owner, self, "status", "-config", cfgPath)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, w, w
	return cmd.Run()
}

func signInTo(ctx context.Context, token, from, clientID, listen string, who user) error {
	if from != "" {
		if err := copyFile(from, token); err != nil {
			return err
		}
		err := copyFile(daemon.EmailFile(from), daemon.EmailFile(token))
		if errors.Is(err, fs.ErrNotExist) {

			err = nil
		}
		return err
	}
	_, err := daemon.SignIn(ctx, clientID, token, listen, os.Stdout, browser(ctx, who))
	if errors.Is(err, daemon.ErrNoAppClient) {
		return errNoKeyForAuth
	}
	return err
}

func copyFile(src, dst string) error {

	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return durable.WriteFile(dst, data)
}

func browser(ctx context.Context, who user) func(string) {
	return func(address string) {
		cmd := exec.CommandContext(ctx, "xdg-open", address)
		if who.name != "" {
			runtime := fmt.Sprintf("/run/user/%d", who.uid)
			env := []string{"XDG_RUNTIME_DIR=" + runtime, "DBUS_SESSION_BUS_ADDRESS=unix:path=" + runtime + "/bus"}
			for _, k := range []string{"DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY"} {
				if v := os.Getenv(k); v != "" {
					env = append(env, k+"="+v)
				}
			}
			args := append(append([]string{"-u", who.name, "env"}, env...), "xdg-open", address)
			cmd = exec.CommandContext(ctx, "sudo", args...)
		}
		if err := cmd.Start(); err == nil {
			go cmd.Wait()
		}
	}
}

func handOver(cfgPath, token string, who user) error {
	if os.Geteuid() == 0 {
		_, err := daemon.TakeSignIn(cfgPath, token, daemon.Owner{UID: who.uid, GID: who.gid, Home: who.home})
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stdout, "sudo gives the sign-in to the service:")

	cmd := exec.CommandContext(context.Background(), "sudo", self, takeSignInCmd, "-config", cfgPath, "-from", token,
		"-uid", strconv.FormatUint(uint64(who.uid), 10), "-gid", strconv.FormatUint(uint64(who.gid), 10),
		"-home", who.home)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("sudo %s: %w", takeSignInCmd, err)
	}
	return nil
}

func takeSignIn(args []string) error {
	fl := flag.NewFlagSet(takeSignInCmd, flag.ContinueOnError)
	cfgPath := fl.String("config", defaultConfig, "the config file of the service")
	from := fl.String("from", "", "the token file to take")
	uid := fl.Uint("uid", 0, "the uid of who signed in")
	gid := fl.Uint("gid", 0, "the gid of who signed in")
	home := fl.String("home", "", "the home folder of who signed in, where mount_in goes")
	if err := parseFlags(fl, args); err != nil {
		return err
	}
	if *from == "" || *uid == 0 || *home == "" || fl.NArg() > 0 {
		return badUsage(errors.New("-from, -uid and -home are required, and nothing else"))
	}

	_, err := daemon.TakeSignIn(*cfgPath, *from, daemon.Owner{UID: uint32(*uid), GID: uint32(*gid), Home: *home})
	return err
}
