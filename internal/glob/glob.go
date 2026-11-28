// Package glob matches slash-separated paths against patterns in which "**"
// as a whole segment matches zero or more segments and every other segment
// uses path.Match syntax (so "*" never crosses a "/").
package glob

import (
	"fmt"
	"path"
	"strings"
)

// Pattern is a compiled glob.
type Pattern struct {
	raw  string
	segs []string
}

// Compile validates and compiles pattern. Patterns are relative: a leading
// "/" or a ".." segment is an error, and a leading "./" is dropped.
func Compile(pattern string) (Pattern, error) {
	p := strings.TrimPrefix(pattern, "./")
	if p == "" || strings.HasPrefix(p, "/") {
		return Pattern{}, fmt.Errorf("invalid glob %q: must be a non-empty relative path", pattern)
	}
	segs := strings.Split(strings.TrimSuffix(p, "/"), "/")
	for _, s := range segs {
		if s == ".." || s == "" {
			return Pattern{}, fmt.Errorf("invalid glob %q: empty or '..' segment", pattern)
		}
		if s == "**" {
			continue
		}
		if _, err := path.Match(s, ""); err != nil {
			return Pattern{}, fmt.Errorf("invalid glob %q: %v", pattern, err)
		}
	}
	return Pattern{raw: pattern, segs: segs}, nil
}

// String returns the pattern as written.
func (p Pattern) String() string { return p.raw }

// Match reports whether the slash-separated relative path name matches.
func (p Pattern) Match(name string) bool {
	return match(p.segs, strings.Split(name, "/"))
}

func match(pat, name []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			rest := pat[1:]
			for i := 0; i <= len(name); i++ {
				if match(rest, name[i:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		if ok, _ := path.Match(pat[0], name[0]); !ok {
			return false
		}
		pat, name = pat[1:], name[1:]
	}
	return len(name) == 0
}

// Set is a list of patterns that matches a path if any member does.
type Set []Pattern

// CompileAll compiles every pattern, failing on the first invalid one.
func CompileAll(patterns []string) (Set, error) {
	s := make(Set, 0, len(patterns))
	for _, raw := range patterns {
		p, err := Compile(raw)
		if err != nil {
			return nil, err
		}
		s = append(s, p)
	}
	return s, nil
}

// Match reports whether any pattern in s matches name.
func (s Set) Match(name string) bool {
	for _, p := range s {
		if p.Match(name) {
			return true
		}
	}
	return false
}
