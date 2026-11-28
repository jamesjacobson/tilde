// Package resolve maps files in a dotfiles repo to their target paths in
// $HOME. It never writes to the filesystem.
//
// See DESIGN.md: Mental model and Precedence and resolution.
package resolve

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jamesjacobson/tilde/internal/glob"
)

// BaseLayer is the repo directory that mirrors $HOME on every host.
const BaseLayer = "home"

// TemplateSuffix is reserved for future templating; such files are skipped.
const TemplateSuffix = ".tmpl"

// builtinIgnores match a base name in any layer, file or directory.
var builtinIgnores = []string{
	".DS_Store", "._*", "Thumbs.db", // OS litter
	".git", ".gitkeep", // VCS
	"*.swp", "*.swo", "*~", ".#*", "#*#", // editor files
}

var builtin = mustCompile(builtinIgnores)

func mustCompile(patterns []string) glob.Set {
	s, err := glob.CompileAll(patterns)
	if err != nil {
		panic(err)
	}
	return s
}

// Ignored reports whether the repo-relative path (e.g. "home/.vimrc.swp")
// would be skipped by Resolve: it or one of its directories matches a
// built-in or configured ignore, or it is a template.
func Ignored(repoRel string, ignore glob.Set) bool {
	if strings.HasSuffix(repoRel, TemplateSuffix) {
		return true
	}
	for p := repoRel; p != "." && p != "/"; p = path.Dir(p) {
		if builtin.Match(path.Base(p)) || ignore.Match(p) {
			return true
		}
	}
	return false
}

// Mode says how a target is deployed.
type Mode int

const (
	Link Mode = iota // symlink to the source
	Copy             // regular-file copy of the source
)

func (m Mode) String() string {
	if m == Copy {
		return "copy"
	}
	return "link"
}

// Options selects the layers and filters for a resolution.
type Options struct {
	OS, Host string   // select os/<OS>/ and host/<Host>/; empty skips the layer
	Ignore   glob.Set // repo-relative globs never deployed (in addition to built-ins)
	Copy     glob.Set // repo-relative globs deployed by copy
}

// Entry is one target and the source that wins it.
type Entry struct {
	Rel        string   // target path relative to $HOME, slash-separated
	Target     string   // absolute target path
	Source     string   // absolute path of the winning source
	SourceRel  string   // winning source relative to the repo, e.g. "host/mbp/.gitconfig"
	Overridden []string // lower-layer sources for Rel, repo-relative, highest first
	Mode       Mode
}

// Problem is something wrong with the repo itself. Errors block apply;
// warnings are only reported.
type Problem struct {
	Path  string // repo-relative path
	Msg   string
	Error bool
}

func (p Problem) String() string { return p.Path + ": " + p.Msg }

// Result is the outcome of Resolve.
type Result struct {
	Entries  []Entry // sorted by Rel
	Problems []Problem
}

// Layers returns the repo-relative layer directories in precedence order,
// lowest first.
func Layers(osName, host string) []string {
	ls := []string{BaseLayer}
	if osName != "" {
		ls = append(ls, path.Join("os", osName))
	}
	if host != "" {
		ls = append(ls, path.Join("host", host))
	}
	return ls
}

// Resolve walks the selected layers of repoDir and returns, for every target
// path, the source in the highest layer that has it. Only regular files are
// returned; directories are traversed but never targets, symlinks are never
// followed. Anything outside the layer directories is never deployed.
func Resolve(repoDir, homeDir string, opt Options) (Result, error) {
	repoDir, err := filepath.Abs(repoDir)
	if err != nil {
		return Result{}, err
	}
	homeDir, err = filepath.Abs(homeDir)
	if err != nil {
		return Result{}, err
	}
	var res Result
	sources := map[string][]string{} // rel -> repo-relative sources, lowest layer first
	dirs := map[string]string{}      // rel of a directory -> repo-relative path (first seen)

	for _, layer := range Layers(opt.OS, opt.Host) {
		root := filepath.Join(repoDir, filepath.FromSlash(layer))
		if _, err := os.Lstat(root); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			rel, relErr := filepath.Rel(root, p)
			if relErr != nil {
				return relErr
			}
			rel = filepath.ToSlash(rel)
			repoRel := path.Join(layer, rel)
			if err != nil {
				res.Problems = append(res.Problems, Problem{repoRel, fmt.Sprintf("cannot read: %v", unwrapPath(err)), true})
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if rel == "." {
				if !d.IsDir() {
					res.Problems = append(res.Problems, Problem{layer, "layer is not a directory", true})
				}
				return nil
			}
			if builtin.Match(path.Base(rel)) || opt.Ignore.Match(repoRel) {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			switch {
			case d.IsDir():
				if _, ok := dirs[rel]; !ok {
					dirs[rel] = repoRel
				}
			case strings.HasSuffix(rel, TemplateSuffix):
				res.Problems = append(res.Problems, Problem{repoRel, "templates (" + TemplateSuffix + ") are reserved and not deployed", false})
			case d.Type().IsRegular():
				sources[rel] = append(sources[rel], repoRel)
			case d.Type()&fs.ModeSymlink != 0:
				res.Problems = append(res.Problems, Problem{repoRel, "is a symlink; only regular files are deployed, so it is skipped", false})
			default:
				res.Problems = append(res.Problems, Problem{repoRel, "is not a regular file; skipped", false})
			}
			return nil
		})
		if err != nil {
			return Result{}, err
		}
	}

	rels := make([]string, 0, len(sources))
	for rel := range sources {
		rels = append(rels, rel)
	}
	sort.Strings(rels)

	for _, rel := range rels {
		srcs := sources[rel]
		// A path that is a file in one layer and a directory in another.
		if d, ok := dirs[rel]; ok {
			res.Problems = append(res.Problems, Problem{srcs[len(srcs)-1], fmt.Sprintf("is a file, but %s is a directory", d), true})
			continue
		}
		if a := fileAncestor(rel, sources); a != "" {
			res.Problems = append(res.Problems, Problem{srcs[len(srcs)-1], fmt.Sprintf("needs %s to be a directory, but %s is a file", a, last(sources[a])), true})
			continue
		}

		win := srcs[len(srcs)-1]
		e := Entry{
			Rel:       rel,
			Target:    filepath.Join(homeDir, filepath.FromSlash(rel)),
			Source:    filepath.Join(repoDir, filepath.FromSlash(win)),
			SourceRel: win,
		}
		for i := len(srcs) - 2; i >= 0; i-- {
			e.Overridden = append(e.Overridden, srcs[i])
		}
		// Copy mode is sticky across layers: if any source of this target is
		// listed in copy, the target is copied (DESIGN.md: Precedence).
		for _, s := range srcs {
			if opt.Copy.Match(s) {
				e.Mode = Copy
				break
			}
		}
		res.Entries = append(res.Entries, e)
	}
	sort.SliceStable(res.Problems, func(i, j int) bool { return res.Problems[i].Path < res.Problems[j].Path })
	return res, nil
}

// Lookup returns the entry for rel, if any.
func (r Result) Lookup(rel string) (Entry, bool) {
	i := sort.Search(len(r.Entries), func(i int) bool { return r.Entries[i].Rel >= rel })
	if i < len(r.Entries) && r.Entries[i].Rel == rel {
		return r.Entries[i], true
	}
	return Entry{}, false
}

// fileAncestor returns the nearest ancestor of rel that is itself a file
// target, or "".
func fileAncestor(rel string, sources map[string][]string) string {
	for d := path.Dir(rel); d != "."; d = path.Dir(d) {
		if _, ok := sources[d]; ok {
			return d
		}
	}
	return ""
}

func last(s []string) string { return s[len(s)-1] }

// unwrapPath drops the path from a *fs.PathError; the caller prints it.
func unwrapPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}
