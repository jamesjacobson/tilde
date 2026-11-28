// Package cli implements tilde's command-line interface.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
)

// Exit codes. See DESIGN.md: Commands.
const (
	exitOK      = 0
	exitError   = 1
	exitPending = 2 // tilde plan: changes are pending
)

// IO is the process environment a command runs in.
type IO struct {
	In          io.Reader
	Out, Err    io.Writer
	Interactive bool // In is a terminal, so apply may prompt
}

type command struct {
	name    string
	usage   string // argument synopsis, e.g. "<git-url> [--dir D]"
	summary string
	run     func(args []string, io IO) int
}

// commands is the complete, ordered list of subcommands.
var commands []command

func init() {
	commands = []command{
		{"init", "<git-url> [--dir D] [--yes]", "Clone a dotfiles repo, then apply it", runInit},
		{"plan", "[--dir D]", "Show the actions apply would take (read-only)", runPlan},
		{"apply", "[--dir D] [--yes]", "Show the plan, confirm, then carry it out", runApply},
		{"adopt", "<path> [--os|--host] [--force] [--yes] [--dir D]", "Move a file from $HOME into the repo and link it back", runAdopt},
		{"which", "<path> [--dir D]", "Show which layer provides a target", runWhich},
	}
}

// Run executes tilde with args (excluding the program name) and returns the
// process exit code.
func Run(args []string, io IO) int {
	fs := flag.NewFlagSet("tilde", flag.ContinueOnError)
	fs.SetOutput(io.Err)
	fs.Usage = func() {} // printed below, so help goes to stdout and errors to stderr
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage(io.Out)
			return exitOK
		}
		printUsage(io.Err)
		return exitError
	}

	rest := fs.Args()
	if len(rest) == 0 {
		printUsage(io.Err)
		return exitError
	}
	name := rest[0]
	if name == "help" {
		printUsage(io.Out)
		return exitOK
	}
	for _, c := range commands {
		if c.name == name {
			return c.run(rest[1:], io)
		}
	}
	fmt.Fprintf(io.Err, "tilde: unknown command %q\n\n", name)
	printUsage(io.Err)
	return exitError
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: tilde <command> [arguments]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	for _, c := range commands {
		fmt.Fprintf(w, "  %-6s %-49s %s\n", c.name, c.usage, c.summary)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Run 'tilde <command> -h' for a command's flags.")
}

// parseArgs parses flags that may appear before, between or after positional
// arguments, and returns the positional arguments.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return positional, nil
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

// parseExit maps a flag-parse error to an exit code: -h/--help is success
// (the flag package has already printed the usage).
func parseExit(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	return exitError
}

// newFlags returns a flag set for subcommand name with a usage message.
func newFlags(name string, io IO) *flag.FlagSet {
	fs := flag.NewFlagSet("tilde "+name, flag.ContinueOnError)
	fs.SetOutput(io.Err)
	for _, c := range commands {
		if c.name == name {
			fs.Usage = func() {
				fmt.Fprintf(fs.Output(), "Usage: tilde %s %s\n\n%s.\n\n", c.name, c.usage, c.summary)
				fs.PrintDefaults()
			}
		}
	}
	return fs
}
