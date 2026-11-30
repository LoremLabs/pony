package cli

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"strings"
	"time"

	"github.com/loremlabs/pony/internal/api"
)

// pony attach [-f] [<pony>]: share this computer with a pony, working in
// this folder. txco does it: `txco attach <server>?pony=<pony>` opens the
// site's /attach page, where you confirm and the pony is already chosen,
// then shares this computer in the background until `pony detach` (OnePony
// docs/0086 §6); with -f (--foreground), in this terminal, showing what runs,
// until Ctrl-C. pony only finds txco and hands the terminal to it.
//
// pony detach [<pony>]: stop sharing, by `txco detach`.

// For tests.
var (
	lookTxco = func() (string, error) { return exec.LookPath("txco") }
	// txcoTakesSite says whether this txco can attach to a site, by its
	// usage: `txco attach <code>` came first.
	txcoTakesSite = func(path string) bool {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var out bytes.Buffer
		cmd := exec.CommandContext(ctx, path, "attach", "-h")
		cmd.Stdout, cmd.Stderr = &out, &out
		_ = cmd.Run()
		return strings.Contains(out.String(), "<site>")
	}
	// txcoKnows says whether this txco's usage for a command names word:
	// what a newer txco can do that an older one cannot.
	txcoKnows = func(path, command, word string) bool {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var out bytes.Buffer
		cmd := exec.CommandContext(ctx, path, command, "-h")
		cmd.Stdout, cmd.Stderr = &out, &out
		_ = cmd.Run()
		return strings.Contains(out.String(), word)
	}
	// handTo runs txco in pony's place (attach_unix.go, attach_windows.go).
	handTo = execTxco
)

const txcoInstall = "brew install loremlabs/txco/txco"

func runAttach(args []string, b Build, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("attach", flag.ContinueOnError)
	fs.SetOutput(stderr)
	server := fs.String("server", "", serverHelp)
	foreground := fs.Bool("foreground", false, "share from this terminal, showing what runs, until Ctrl-C")
	fs.BoolVar(foreground, "f", false, "the same as --foreground")
	fs.Usage = func() {
		fmt.Fprint(stderr, `Usage: pony attach [-f] [<pony>]

Share this computer with a pony, working in this folder. You confirm in your
browser, and it goes on sharing in the background: 'pony detach' stops it,
and 'txco attach logs -f' shows what runs here. With -f it shares from this
terminal instead, showing what runs, until Ctrl-C. Needs txco.

Flags:
`)
		fs.PrintDefaults()
	}
	pos, code, ok := parse(fs, args, 1)
	if !ok {
		return code
	}
	if len(pos) == 1 && !slugRE.MatchString(pos[0]) {
		fmt.Fprintf(stderr, "pony: %q is not a pony (pony list shows them)\n", pos[0])
		return ExitUsage
	}
	if *server == "" {
		*server = getenv("ONEPONY_SERVER")
	}
	c, err := api.New(*server, "", b.Version)
	if err != nil {
		fmt.Fprintf(stderr, "pony: %v\n", err)
		return ExitUsage
	}
	path, err := lookTxco()
	if err != nil {
		fmt.Fprintf(stderr, "pony: attach needs txco. Install it:\n\n  %s\n\n", txcoInstall)
		return ExitError
	}
	if !txcoTakesSite(path) {
		fmt.Fprintf(stderr, "pony: %s is too old to attach. Update it:\n\n  brew upgrade txco\n\n", path)
		return ExitError
	}
	site := c.Server
	if len(pos) == 1 {
		site += "?" + url.Values{"pony": {pos[0]}}.Encode()
	}
	argv := []string{"txco", "attach", site}
	if *foreground {
		// An older txco shares in the foreground anyway, and has no flag for it.
		if txcoKnows(path, "attach", "foreground") {
			argv = []string{"txco", "attach", "--foreground", site}
		}
	}
	return handTo(path, argv, stderr)
}

func runDetach(args []string, b Build, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("detach", flag.ContinueOnError)
	fs.SetOutput(stderr)
	all := fs.Bool("all", false, "stop sharing with every pony this computer is shared with")
	fs.Usage = func() {
		fmt.Fprint(stderr, `Usage: pony detach [<pony>] [--all]

Stop sharing this computer: what 'pony attach' started in the background
ends, and so does any task the pony had running here. Needs txco.

Flags:
`)
		fs.PrintDefaults()
	}
	pos, code, ok := parse(fs, args, 1)
	if !ok {
		return code
	}
	if len(pos) == 1 && !slugRE.MatchString(pos[0]) {
		fmt.Fprintf(stderr, "pony: %q is not a pony (pony list shows them)\n", pos[0])
		return ExitUsage
	}
	path, err := lookTxco()
	if err != nil {
		fmt.Fprintf(stderr, "pony: detach needs txco. Install it:\n\n  %s\n\n", txcoInstall)
		return ExitError
	}
	if !txcoKnows(path, "detach", "txco detach") {
		fmt.Fprintf(stderr, "pony: %s is too old to detach; stop it with Ctrl-C in its terminal, or update it:\n\n  brew upgrade txco\n\n", path)
		return ExitError
	}
	argv := []string{"txco", "detach"}
	if *all {
		argv = append(argv, "--all")
	}
	argv = append(argv, pos...)
	return handTo(path, argv, stderr)
}
