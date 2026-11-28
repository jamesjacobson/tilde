package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/jamesjacobson/tilde/internal/plan"
	"github.com/jamesjacobson/tilde/internal/platform"
)

func runPlan(args []string, io IO) int {
	fs := newFlags("plan", io)
	dir := fs.String("dir", "", "dotfiles repo `path`")
	if rest, err := parseArgs(fs, args); err != nil {
		return parseExit(err)
	} else if len(rest) > 0 {
		fmt.Fprintf(io.Err, "tilde plan: unexpected argument %q\n", rest[0])
		return exitError
	}
	s, err := load(*dir)
	if err != nil {
		fmt.Fprintf(io.Err, "tilde plan: %v\n", err)
		return exitError
	}
	p, err := s.plan()
	if err != nil {
		fmt.Fprintf(io.Err, "tilde plan: %v\n", err)
		return exitError
	}
	render(io.Out, p)
	switch {
	case p.Count(plan.Error) > 0:
		return exitError
	case p.HasChanges():
		return exitPending
	}
	return exitOK
}

func runApply(args []string, io IO) int {
	fs := newFlags("apply", io)
	dir := fs.String("dir", "", "dotfiles repo `path`")
	yes := fs.Bool("yes", false, "apply without asking (the plan is still printed)")
	if rest, err := parseArgs(fs, args); err != nil {
		return parseExit(err)
	} else if len(rest) > 0 {
		fmt.Fprintf(io.Err, "tilde apply: unexpected argument %q\n", rest[0])
		return exitError
	}
	return apply(*dir, *yes, "apply", io)
}

// apply prints the plan, asks for confirmation and executes it. It is shared
// by apply and init.
func apply(dir string, yes bool, cmd string, io IO) int {
	fail := func(format string, args ...any) int {
		fmt.Fprintf(io.Err, "tilde "+cmd+": "+format+"\n", args...)
		return exitError
	}
	s, err := load(dir)
	if err != nil {
		return fail("%v", err)
	}
	p, err := s.plan()
	if err != nil {
		return fail("%v", err)
	}
	render(io.Out, p)

	if n := p.Count(plan.Error); n > 0 {
		return fail("refusing to apply: the plan has %s; fix them and try again", count(n, "error"))
	}
	if p.HasChanges() && !yes {
		if !io.Interactive {
			return fail("refusing to apply without --yes (stdin is not a terminal)")
		}
		if !confirm(io, "Apply these changes? [y/N] ") {
			fmt.Fprintln(io.Out, "Aborted; nothing changed.")
			return exitError
		}
	}

	res, err := plan.Execute(p, plan.ExecOptions{})
	if err != nil {
		if len(res.Done) > 0 {
			fmt.Fprintf(io.Err, "tilde %s: %s were made before stopping\n", cmd, count(len(res.Done), "change"))
		}
		return fail("aborted: %v", err)
	}
	if len(res.Done) > 0 {
		fmt.Fprintf(io.Out, "Applied %s.\n", count(len(res.Done), "change"))
	}
	if res.BackupDir != "" {
		fmt.Fprintf(io.Out, "Replaced files were backed up to %s\n", s.tilde(res.BackupDir))
	}
	return exitOK
}

// confirm prompts and reports whether the answer is yes.
func confirm(io IO, prompt string) bool {
	fmt.Fprint(io.Out, prompt)
	line, _ := bufio.NewReader(io.In).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}

func runInit(args []string, io IO) int {
	fs := newFlags("init", io)
	dir := fs.String("dir", "", "clone into `path` (default ~/.dotfiles); recorded for later commands")
	yes := fs.Bool("yes", false, "apply without asking (the plan is still printed)")
	rest, err := parseArgs(fs, args)
	if err != nil {
		return parseExit(err)
	}
	if len(rest) != 1 {
		fmt.Fprintln(io.Err, "usage: tilde init <git-url> [--dir D] [--yes]")
		return exitError
	}
	fail := func(format string, args ...any) int {
		fmt.Fprintf(io.Err, "tilde init: "+format+"\n", args...)
		return exitError
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return fail("%v", err)
	}
	repo, err := platform.RepoDir(*dir, home)
	if err != nil {
		return fail("%v", err)
	}
	if entries, err := os.ReadDir(repo); err == nil && len(entries) > 0 {
		return fail("%s already exists and is not empty", plan.TildePath(repo, home))
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fail("%s already exists and is not an empty directory", plan.TildePath(repo, home))
	}
	if _, err := exec.LookPath("git"); err != nil {
		return fail("git is required but was not found in PATH")
	}

	git := exec.Command("git", "clone", "--", rest[0], repo)
	git.Stdout, git.Stderr = io.Out, io.Err
	if err := git.Run(); err != nil {
		return fail("git clone failed: %v", err)
	}
	if *dir != "" {
		if err := platform.RecordRepoDir(repo, home); err != nil {
			return fail("recording repo path: %v", err)
		}
	}
	fmt.Fprintln(io.Out)
	code := apply(repo, *yes, "init", io)
	if code != exitOK {
		fmt.Fprintf(io.Err, "The repo is cloned at %s; run 'tilde apply' when ready.\n", plan.TildePath(repo, home))
	}
	return code
}

func runWhich(args []string, io IO) int {
	fs := newFlags("which", io)
	dir := fs.String("dir", "", "dotfiles repo `path`")
	rest, err := parseArgs(fs, args)
	if err != nil {
		return parseExit(err)
	}
	if len(rest) != 1 {
		fmt.Fprintln(io.Err, "usage: tilde which <path> [--dir D]")
		return exitError
	}
	s, err := load(*dir)
	if err != nil {
		fmt.Fprintf(io.Err, "tilde which: %v\n", err)
		return exitError
	}
	target, rel, err := s.homeRel(rest[0])
	if err != nil {
		fmt.Fprintf(io.Err, "tilde which: %v\n", err)
		return exitError
	}
	e, ok := s.resolved.Lookup(rel)
	if !ok {
		fmt.Fprintf(io.Err, "%s: not managed by tilde (layers: %s)\n", s.tilde(target), strings.Join(layerNames(s), ", "))
		return exitError
	}
	fmt.Fprintf(io.Out, "%s <- %s (%s)\n", s.tilde(target), e.SourceRel, e.Mode)
	for _, o := range e.Overridden {
		fmt.Fprintf(io.Out, "  overrides %s\n", o)
	}
	return exitOK
}

func layerNames(s *session) []string {
	var out []string
	for _, l := range layersOf(s) {
		out = append(out, l+"/")
	}
	return out
}

// homeRel turns a command-line path (absolute, relative to the working
// directory, or starting with ~/) into an absolute target and its
// $HOME-relative form.
func (s *session) homeRel(arg string) (target, rel string, err error) {
	target, err = filepath.Abs(platform.ExpandHome(arg, s.home))
	if err != nil {
		return "", "", err
	}
	r, err := filepath.Rel(s.home, target)
	if err != nil || r == "." || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("%s is not inside $HOME (%s)", arg, s.home)
	}
	return target, filepath.ToSlash(r), nil
}
