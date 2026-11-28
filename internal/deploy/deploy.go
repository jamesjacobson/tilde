// Package deploy puts resolved source files in place in $HOME.
//
// v0 only creates missing symlinks. It never modifies or removes anything that
// already exists at a target; conflicts are reported and left alone.
package deploy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"tilde/internal/resolve"
)

// Status says what Link did with one target.
type Status int

const (
	Linked   Status = iota // a new symlink was created
	UpToDate               // already a symlink to the right source
	Exists                 // something else is there; left untouched
	Failed                 // an error occurred; see Outcome.Err
)

func (s Status) String() string {
	switch s {
	case Linked:
		return "linked"
	case UpToDate:
		return "up to date"
	case Exists:
		return "exists"
	case Failed:
		return "failed"
	}
	return fmt.Sprintf("Status(%d)", int(s))
}

// Outcome is the result for one pair.
type Outcome struct {
	Pair   resolve.Pair
	Status Status
	Err    error
}

// Link ensures each target is a symlink to its source, creating parent
// directories as needed. Existing targets that are not the correct symlink are
// left untouched and reported as Exists. It processes every pair even if some
// fail.
func Link(pairs []resolve.Pair) []Outcome {
	out := make([]Outcome, 0, len(pairs))
	for _, p := range pairs {
		st, err := link(p)
		out = append(out, Outcome{Pair: p, Status: st, Err: err})
	}
	return out
}

func link(p resolve.Pair) (Status, error) {
	fi, err := os.Lstat(p.Target)
	switch {
	case err == nil:
		if fi.Mode()&fs.ModeSymlink != 0 {
			if dest, err := os.Readlink(p.Target); err == nil && dest == p.Source {
				return UpToDate, nil
			}
		}
		return Exists, nil
	case !errors.Is(err, fs.ErrNotExist):
		return Failed, err
	}

	if err := os.MkdirAll(filepath.Dir(p.Target), 0o755); err != nil {
		return Failed, err
	}
	if err := os.Symlink(p.Source, p.Target); err != nil {
		return Failed, err
	}
	return Linked, nil
}
