package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
)

func runInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("tilde init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "", "clone into `path` (default ~/.dotfiles)")

	// Allow flags before or after the URL: tilde init URL --dir D.
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return parseExit(err)
		}
		if fs.NArg() == 0 {
			break
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(positional) != 1 {
		fmt.Fprintln(stderr, "usage: tilde init <git-url> [--dir D]")
		return exitError
	}
	url := positional[0]

	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(stderr, "tilde init: %v\n", err)
		return exitError
	}
	repo := *dir
	if repo == "" {
		repo = filepath.Join(home, defaultRepoDir)
	}
	if repo, err = filepath.Abs(repo); err != nil {
		fmt.Fprintf(stderr, "tilde init: %v\n", err)
		return exitError
	}

	if empty, err := isEmptyOrMissing(repo); err != nil {
		fmt.Fprintf(stderr, "tilde init: %v\n", err)
		return exitError
	} else if !empty {
		fmt.Fprintf(stderr, "tilde init: %s already exists and is not empty\n", repo)
		return exitError
	}

	git := exec.Command("git", "clone", "--", url, repo)
	git.Stdout, git.Stderr = stdout, stderr
	if err := git.Run(); err != nil {
		fmt.Fprintf(stderr, "tilde init: git clone failed: %v\n", err)
		return exitError
	}
	return apply(repo, home, stdout, stderr)
}

// isEmptyOrMissing reports whether dir does not exist or is an empty directory.
func isEmptyOrMissing(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return true, nil
	case err != nil:
		if fi, statErr := os.Stat(dir); statErr == nil && !fi.IsDir() {
			return false, nil // a file is in the way
		}
		return false, err
	}
	return len(entries) == 0, nil
}
