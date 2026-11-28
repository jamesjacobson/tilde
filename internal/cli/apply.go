package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tilde/internal/deploy"
	"tilde/internal/resolve"
)

// defaultRepoDir is the repo location relative to $HOME. Full resolution
// ($TILDE_DIR, ~/.config/tilde/dir) is DESIGN.md: Precedence and resolution.
const defaultRepoDir = ".dotfiles"

func runApply(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("tilde apply", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "", "dotfiles repo `path` (default ~/.dotfiles)")
	// Accepted now so scripts can pass it; v0 has no confirmation prompt yet.
	fs.Bool("yes", false, "don't ask for confirmation")
	if err := fs.Parse(args); err != nil {
		return parseExit(err)
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "tilde apply: unexpected argument %q\n", fs.Arg(0))
		return exitError
	}

	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(stderr, "tilde apply: %v\n", err)
		return exitError
	}
	repo := *dir
	if repo == "" {
		repo = filepath.Join(home, defaultRepoDir)
	}
	return apply(repo, home, stdout, stderr)
}

// apply links every resolved target from repo into home and reports what it
// did. It is shared by apply and init.
func apply(repo, home string, stdout, stderr io.Writer) int {
	if fi, err := os.Stat(repo); err != nil || !fi.IsDir() {
		fmt.Fprintf(stderr, "tilde apply: repo %s is not a directory\n", repo)
		return exitError
	}
	pairs, err := resolve.Resolve(repo, home)
	if err != nil {
		fmt.Fprintf(stderr, "tilde apply: %v\n", err)
		return exitError
	}

	var linked, current, skipped, failed int
	for _, o := range deploy.Link(pairs) {
		target := tildePath(o.Pair.Target, home)
		switch o.Status {
		case deploy.Linked:
			linked++
			fmt.Fprintf(stdout, "link  %s -> %s\n", target, o.Pair.Source)
		case deploy.UpToDate:
			current++
		case deploy.Exists:
			skipped++
			fmt.Fprintf(stderr, "skip  %s: already exists and is not a link to the repo; left untouched\n", target)
		case deploy.Failed:
			failed++
			fmt.Fprintf(stderr, "error %s: %v\n", target, o.Err)
		}
	}
	fmt.Fprintf(stdout, "%d linked, %d up to date, %d skipped, %d failed\n", linked, current, skipped, failed)
	if failed > 0 {
		return exitError
	}
	return exitOK
}

// tildePath abbreviates a path under home as ~/....
func tildePath(path, home string) string {
	if rel, err := filepath.Rel(home, path); err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
		return "~/" + filepath.ToSlash(rel)
	}
	return path
}
