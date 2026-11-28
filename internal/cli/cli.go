// Package cli implements tilde's command-line interface.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
)

// Exit codes. Plan also uses 2 ("changes pending"); see DESIGN.md: Commands.
const (
	exitOK    = 0
	exitError = 1
)

type command struct {
	name    string
	usage   string // argument synopsis, e.g. "<git-url> [--dir D]"
	summary string
	run     func(args []string, stdout, stderr io.Writer) int
}

// commands is the complete, ordered list of subcommands.
var commands = []command{
	{"init", "<git-url> [--dir D]", "Clone a dotfiles repo, then apply it", runInit},
	{"plan", "", "Show the actions apply would take (read-only)", notImplemented("plan")},
	{"apply", "[--yes]", "Show the plan, confirm, then carry it out", runApply},
	{"adopt", "<path> [--os|--host]", "Move a file from $HOME into the repo and link it back", notImplemented("adopt")},
	{"which", "<path>", "Show which layer provides a target", notImplemented("which")},
}

// Run executes tilde with args (excluding the program name) and returns the
// process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("tilde", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {} // printed below, so help goes to stdout and errors to stderr
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage(stdout)
			return exitOK
		}
		printUsage(stderr)
		return exitError
	}

	rest := fs.Args()
	if len(rest) == 0 {
		printUsage(stderr)
		return exitError
	}
	name := rest[0]
	if name == "help" {
		printUsage(stdout)
		return exitOK
	}
	for _, c := range commands {
		if c.name == name {
			return c.run(rest[1:], stdout, stderr)
		}
	}
	fmt.Fprintf(stderr, "tilde: unknown command %q\n\n", name)
	printUsage(stderr)
	return exitError
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: tilde <command> [arguments]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	for _, c := range commands {
		syn := c.name
		if c.usage != "" {
			syn += " " + c.usage
		}
		fmt.Fprintf(w, "  %-30s %s\n", syn, c.summary)
	}
}

// parseExit maps a subcommand flag-parse error to an exit code: -h/--help is
// success (the flag package has already printed the flag defaults).
func parseExit(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	return exitError
}

func notImplemented(name string) func([]string, io.Writer, io.Writer) int {
	return func(_ []string, _, stderr io.Writer) int {
		fmt.Fprintf(stderr, "tilde %s: not implemented\n", name)
		return exitError
	}
}
