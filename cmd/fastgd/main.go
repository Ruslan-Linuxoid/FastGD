package main

import (
	"flag"
	"fmt"
	"maps"
	"os"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/config"
	"github.com/Ruslan-Linuxoid/FastGD/internal/base/daemon"
)

const defaultConfig = "/etc/fastgd/config.toml"

type command struct {
	summary string
	run     func(args []string) error

	hidden bool
}

func commands() map[string]command {
	return map[string]command{
		"auth": {summary: "sign in as fastgd does; with -token, only write the token file, for another machine",
			run: authCmd},
		"mount": {summary: "bind folders of My Drive to places elsewhere, list and remove the bindings",
			run: mountCmd},
		daemon.HelperCommand: {run: daemon.Helper, hidden: true},
		takeSignInCmd:        {run: takeSignIn, hidden: true},
		"run":                {summary: "mount My Drive and serve it until SIGTERM", run: runCmd},
		"seal-key": {summary: "write a new key of the folders sealed in Drive to the file the config names",
			run: sealKeyCmd},
		"status": {summary: "show dirty files, failing uploads, cache use and the use of Drive's quota",
			run: statusCmd},
		"sync": {summary: "make the running daemon send everything that waits for Drive now", run: syncCmd},
	}
}

func usage() string {
	cmds := commands()
	var b strings.Builder
	b.WriteString("usage: fastgd [-token file]  sign in with the Google account and mount Drive\n" +
		"       fastgd <command> [flags]\n       fastgd --version\n\ncommands:\n")
	for _, name := range slices.Sorted(maps.Keys(cmds)) {
		if cmds[name].hidden {
			continue
		}
		fmt.Fprintf(&b, "  %-8s %s\n", name, cmds[name].summary)
	}
	return b.String()
}

const exitUsage = 2

var version = "dev"

func buildVersion() string {
	bi, _ := debug.ReadBuildInfo()
	return versionOf(version, bi)
}

func versionOf(linked string, bi *debug.BuildInfo) string {
	if linked != "dev" || bi == nil || bi.Main.Version == "" || bi.Main.Version == "(devel)" {
		return linked
	}
	if pseudoVersion.MatchString(bi.Main.Version) || strings.HasSuffix(bi.Main.Version, "+dirty") {
		return linked
	}
	for _, s := range bi.Settings {
		if s.Key == "vcs.modified" && s.Value == "true" {
			return linked
		}
	}
	return bi.Main.Version
}

var pseudoVersion = regexp.MustCompile(`[-.][0-9]{14}-[0-9a-f]{12}(\+[a-z]+)?$`)

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "--version" || os.Args[1] == "version") {
		fmt.Fprintln(os.Stdout, "fastgd", buildVersion())
		return
	}
	if len(os.Args) <= 1 || strings.HasPrefix(os.Args[1], "-") {

		if code := exitCode("fastgd", setupCmd(os.Args[1:]), os.Stderr); code != 0 {
			os.Exit(code)
		}
		return
	}
	cmd, ok := commands()[os.Args[1]]
	if !ok {
		fmt.Fprintf(os.Stderr, "fastgd: unknown command %q\n\n%s", os.Args[1], usage())
		os.Exit(exitUsage)
	}
	if code := exitCode(os.Args[1], cmd.run(os.Args[2:]), os.Stderr); code != 0 {
		os.Exit(code)
	}
}

func loadConfig(name string, args []string, more func(*flag.FlagSet)) (*config.Config, error) {
	cfgPath, rest, err := parseConfigFlags(name, args, more)
	if err != nil {
		return nil, err
	}
	if len(rest) > 0 {
		return nil, badUsage(fmt.Errorf("%s takes no arguments, and got %q", name, rest))
	}
	return config.Load(cfgPath)
}

func parseConfigFlags(name string, args []string, more func(*flag.FlagSet)) (string, []string, error) {
	fl := flag.NewFlagSet(name, flag.ContinueOnError)
	cfgPath := fl.String("config", defaultConfig, "config file")
	if more != nil {
		more(fl)
	}
	if err := parseFlags(fl, args); err != nil {
		return "", nil, err
	}
	return *cfgPath, fl.Args(), nil
}
