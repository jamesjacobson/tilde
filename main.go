// Command tilde is a lightweight dotfiles manager. See DESIGN.md.
package main

import (
	"os"

	"tilde/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
