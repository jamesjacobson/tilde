// Package plan computes the actions that bring $HOME in line with the repo,
// and carries them out. Computing a plan never writes to the filesystem.
//
// See DESIGN.md: Commands (plan, apply) and Safety guarantees.
package plan

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/jamesjacobson/tilde/internal/diff"
	"github.com/jamesjacobson/tilde/internal/resolve"
)

// Kind is the type of an action.
type Kind int

const (
	Create  Kind = iota // target is missing: link or copy it
	Relink              // target is a symlink elsewhere: back it up, then deploy
	Replace             // target is a regular file that differs: back it up, then deploy (a conflict)
	Prune               // target is a stale link into the repo: remove it
	Error               // blocks apply
	Warning             // reported only
)

func (k Kind) String() string {
	return [...]string{"create", "relink", "replace", "prune", "error", "warning"}[k]
}

// Action is one entry in a plan.
type Action struct {
	Kind      Kind
	Mode      resolve.Mode // how Create, Relink and Replace deploy the source
	Rel       string       // target relative to $HOME; "" for repo problems
	Target    string       // absolute target path
	Source    string       // absolute source path
	SourceRel string       // source (or problem path) relative to the repo
	Was       string       // Relink, Prune: the current link destination
	Diff      string       // Replace: unified diff from the current target to the source
	Msg       string       // Error, Warning: the problem; Replace: an optional note

	expect    state // target state at plan time
	expectSrc state // source state at plan time (Create, Relink, Replace)
}

// IsChange reports whether the action modifies $HOME.
func (a Action) IsChange() bool { return a.Kind <= Prune }

// Plan is the complete set of actions for one repo and $HOME.
type Plan struct {
	Repo, Home string
	Actions    []Action
	// Managed lists every target the repo provides, relative to $HOME and
	// sorted. It becomes the manifest after a successful apply.
	Managed []string
}

// Count returns the number of actions of kind k.
func (p Plan) Count(k Kind) int {
	n := 0
	for _, a := range p.Actions {
		if a.Kind == k {
			n++
		}
	}
	return n
}

// HasChanges reports whether applying the plan would modify $HOME.
func (p Plan) HasChanges() bool {
	for _, a := range p.Actions {
		if a.IsChange() {
			return true
		}
	}
	return false
}

// Input is everything Compute needs besides the filesystem.
type Input struct {
	Repo, Home string
	Resolved   resolve.Result
	Manifest   []string // targets from the last apply, relative to $HOME; nil if none
}

// Compute compares the resolved repo with $HOME. It only reads.
func Compute(in Input) Plan {
	p := Plan{Repo: in.Repo, Home: in.Home}
	for _, pr := range in.Resolved.Problems {
		k := Warning
		if pr.Error {
			k = Error
		}
		p.Actions = append(p.Actions, Action{Kind: k, SourceRel: pr.Path, Msg: pr.Msg})
	}

	provided := map[string]bool{}
	for _, e := range in.Resolved.Entries {
		provided[e.Rel] = true
		p.Managed = append(p.Managed, e.Rel)
		if a, ok := planEntry(e, in.Home); ok {
			p.Actions = append(p.Actions, a)
		}
	}

	for _, rel := range in.Manifest {
		if !provided[rel] {
			if a, ok := planStale(rel, in.Repo, in.Home); ok {
				p.Actions = append(p.Actions, a)
			}
		}
	}
	return p
}

// planEntry returns the action needed for one resolved target, or false if
// the target is already up to date.
func planEntry(e resolve.Entry, home string) (Action, bool) {
	a := Action{Mode: e.Mode, Rel: e.Rel, Target: e.Target, Source: e.Source, SourceRel: e.SourceRel}
	fail := func(format string, args ...any) (Action, bool) {
		a.Kind, a.Msg = Error, fmt.Sprintf(format, args...)
		return a, true
	}

	src, srcData, err := observe(e.Source)
	if err != nil {
		return fail("cannot read source %s: %v", e.SourceRel, unwrapPath(err))
	}
	if src.kind != regular {
		return fail("source %s is no longer a regular file", e.SourceRel)
	}
	a.expectSrc = src

	cur, curData, err := observe(e.Target)
	if err != nil {
		return fail("cannot inspect: %v", unwrapPath(err))
	}
	a.expect = cur

	switch cur.kind {
	case absent:
		blocker, err := parentBlocker(e.Target, home)
		if err != nil {
			return fail("cannot inspect parent: %v", unwrapPath(err))
		}
		if blocker != "" {
			return fail("%s is not a directory", TildePath(blocker, home))
		}
		a.Kind = Create
		return a, true

	case symlink:
		if e.Mode == resolve.Link && cur.dest == e.Source {
			return Action{}, false
		}
		a.Kind, a.Was = Relink, cur.dest
		return a, true

	case regular:
		if e.Mode == resolve.Copy && cur.sum == src.sum && cur.perm == src.perm {
			return Action{}, false
		}
		a.Kind = Replace
		a.Diff = diff.Unified(TildePath(e.Target, home)+" (current)", e.SourceRel, curData, srcData)
		switch {
		case cur.sum == src.sum && e.Mode == resolve.Link:
			a.Msg = "same content as the source; replaced by a link"
		case cur.sum == src.sum:
			a.Msg = fmt.Sprintf("mode %04o -> %04o", cur.perm, src.perm)
		case e.Mode == resolve.Copy && cur.perm != src.perm:
			a.Msg = fmt.Sprintf("mode %04o -> %04o", cur.perm, src.perm)
		}
		return a, true

	case directory:
		return fail("is a directory, but %s is a file", e.SourceRel)
	default:
		return fail("is not a regular file, directory or symlink")
	}
}

// planStale handles a target from the last apply that the repo no longer
// provides. Only a symlink into the repo is pruned (DESIGN.md: Safety 4).
func planStale(rel, repo, home string) (Action, bool) {
	if !validRel(rel) {
		return Action{}, false
	}
	target := filepath.Join(home, filepath.FromSlash(rel))
	cur, _, err := observe(target)
	a := Action{Rel: rel, Target: target, expect: cur}
	switch {
	case err != nil:
		a.Kind, a.Msg = Warning, fmt.Sprintf("no longer in the repo, and cannot inspect it: %v", unwrapPath(err))
	case cur.kind == absent:
		return Action{}, false
	case cur.kind == symlink && pointsInto(target, cur.dest, repo):
		a.Kind, a.Was = Prune, cur.dest
	case cur.kind == symlink:
		a.Kind, a.Msg = Warning, "no longer in the repo; it links outside the repo, so it is left alone"
	default:
		a.Kind, a.Msg = Warning, "no longer in the repo; it is not a link into the repo, so it is left alone"
	}
	return a, true
}

// parentBlocker returns the nearest existing ancestor of target that is not a
// directory, or "" if the parent exists or can be created.
func parentBlocker(target, home string) (string, error) {
	for dir := filepath.Dir(target); ; dir = filepath.Dir(dir) {
		fi, err := os.Stat(dir) // follows symlinks: a link to a directory is fine
		switch {
		case err == nil && fi.IsDir():
			return "", nil
		case err == nil:
			return dir, nil
		case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
			// Missing (or below a file): keep walking up to name the blocker.
		default:
			return "", err
		}
		if dir == home || dir == filepath.Dir(dir) {
			return "", nil
		}
	}
}

// pointsInto reports whether the symlink at target with destination dest
// resolves to a path inside repo.
func pointsInto(target, dest, repo string) bool {
	if !filepath.IsAbs(dest) {
		dest = filepath.Join(filepath.Dir(target), dest)
	}
	dest = filepath.Clean(dest)
	for _, r := range repoForms(repo) {
		if strings.HasPrefix(dest, r+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func repoForms(repo string) []string {
	forms := []string{filepath.Clean(repo)}
	if real, err := filepath.EvalSymlinks(repo); err == nil && real != forms[0] {
		forms = append(forms, real)
	}
	return forms
}

// validRel rejects manifest entries that could escape $HOME.
func validRel(rel string) bool {
	return rel != "" && !path.IsAbs(rel) && path.Clean(rel) == rel &&
		rel != ".." && !strings.HasPrefix(rel, "../")
}

// TildePath abbreviates a path under home as ~/....
func TildePath(p, home string) string {
	if rel, err := filepath.Rel(home, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		if rel == "." {
			return "~"
		}
		return "~/" + filepath.ToSlash(rel)
	}
	return p
}

func unwrapPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}
