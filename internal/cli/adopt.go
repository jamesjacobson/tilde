package cli

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jamesjacobson/tilde/internal/plan"
	"github.com/jamesjacobson/tilde/internal/resolve"
)

func layersOf(s *session) []string { return resolve.Layers(s.os, s.host) }

func runAdopt(args []string, io IO) int {
	fs := newFlags("adopt", io)
	dir := fs.String("dir", "", "dotfiles repo `path`")
	toOS := fs.Bool("os", false, "put the file in os/<this os>/ instead of home/")
	toHost := fs.Bool("host", false, "put the file in host/<this host>/ instead of home/")
	force := fs.Bool("force", false, "adopt even if the file looks like a secret")
	yes := fs.Bool("yes", false, "adopt without asking")
	rest, err := parseArgs(fs, args)
	if err != nil {
		return parseExit(err)
	}
	fail := func(format string, args ...any) int {
		fmt.Fprintf(io.Err, "tilde adopt: "+format+"\n", args...)
		return exitError
	}
	if len(rest) != 1 {
		return fail("expected exactly one path\nusage: tilde adopt <path> [--os|--host] [--force] [--yes]")
	}
	if *toOS && *toHost {
		return fail("--os and --host are mutually exclusive")
	}

	s, err := load(*dir)
	if err != nil {
		return fail("%v", err)
	}
	target, rel, err := s.homeRel(rest[0])
	if err != nil {
		return fail("%v", err)
	}
	if inside(target, s.repo) {
		return fail("%s is inside the repo", s.tilde(target))
	}
	if !*force {
		if pat, ok := looksSecret(rel); ok {
			return fail("%s looks like a secret (matches %s); use --force to adopt it anyway", s.tilde(target), pat)
		}
	}

	layers := layersOf(s)
	layer := 0 // index into layers
	switch {
	case *toOS:
		layer = 1
	case *toHost:
		layer = 2
	}
	destRel := path.Join(layers[layer], rel)
	if resolve.Ignored(destRel, s.cfg.Ignore) {
		return fail("%s would be ignored by tilde (built-in ignore, tilde.toml ignore, or %s)", destRel, resolve.TemplateSuffix)
	}

	dest := filepath.Join(s.repo, filepath.FromSlash(destRel))
	ad, err := plan.NewAdoption(rel, target, dest, destRel)
	if err != nil {
		return fail("%s: %v", s.tilde(target), err)
	}

	// Copy mode is sticky across layers, as in Resolve.
	mode := resolve.Link
	sources := []string{destRel}
	if e, ok := s.resolved.Lookup(rel); ok {
		if w := slices.Index(layers, layerOf(e.SourceRel, layers)); w >= layer {
			return fail("%s is already provided by %s; adopting into %s/ would not change what is deployed",
				s.tilde(target), e.SourceRel, layers[layer])
		}
		sources = append(sources, e.SourceRel)
		sources = append(sources, e.Overridden...)
	}
	for _, src := range sources {
		if s.cfg.Copy.Match(src) {
			mode = resolve.Copy
		}
	}

	ad.Mode = mode

	fmt.Fprintln(io.Out, "Adopt:")
	fmt.Fprintf(io.Out, "  move %s -> %s\n", s.tilde(target), destRel)
	if mode == resolve.Copy {
		fmt.Fprintf(io.Out, "  copy %s <- %s\n\n", s.tilde(target), destRel)
	} else {
		fmt.Fprintf(io.Out, "  link %s -> %s\n\n", s.tilde(target), destRel)
	}
	if !*yes {
		if !io.Interactive {
			return fail("refusing to adopt without --yes (stdin is not a terminal)")
		}
		if !confirm(io, "Adopt this file? [y/N] ") {
			fmt.Fprintln(io.Out, "Aborted; nothing changed.")
			return exitError
		}
	}
	if err := plan.ExecuteAdopt(ad, s.home); err != nil {
		if errors.Is(err, plan.ErrChanged) {
			return fail("aborted: %v", err)
		}
		return fail("%v", err)
	}
	fmt.Fprintf(io.Out, "Adopted %s into %s. Commit it in %s.\n", s.tilde(target), destRel, s.tilde(s.repo))
	return exitOK
}

// layerOf returns the layer that repo-relative path p belongs to.
func layerOf(p string, layers []string) string {
	for i := len(layers) - 1; i >= 0; i-- {
		if strings.HasPrefix(p, layers[i]+"/") {
			return layers[i]
		}
	}
	return ""
}

// inside reports whether p is dir or below it.
func inside(p, dir string) bool {
	r, err := filepath.Rel(dir, p)
	return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}
