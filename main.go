// Command tilde is a lightweight dotfiles manager. See DESIGN.md.
package main

import (
	"os"

	"golang.org/x/term"

	"github.com/jamesjacobson/tilde/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], cli.IO{
		In:          os.Stdin,
		Out:         os.Stdout,
		Err:         os.Stderr,
		Interactive: term.IsTerminal(int(os.Stdin.Fd())),
	}))
}
