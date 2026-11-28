package plan

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/jamesjacobson/tilde/internal/resolve"
)

// Adoption moves one regular file from $HOME into the repo and deploys it
// back to where it was.
type Adoption struct {
	Rel     string // target relative to $HOME
	Target  string // absolute path in $HOME
	Dest    string // absolute path in the repo
	DestRel string // repo-relative path, e.g. "home/.zshrc"
	Mode    resolve.Mode

	expect state
}

// NewAdoption checks that target can be adopted into dest and records its
// current state. The caller sets Mode. It only reads.
func NewAdoption(rel, target, dest, destRel string) (Adoption, error) {
	cur, _, err := observe(target)
	if err != nil {
		return Adoption{}, err
	}
	switch cur.kind {
	case absent:
		return Adoption{}, errors.New("does not exist")
	case symlink:
		return Adoption{}, fmt.Errorf("is a symlink (-> %s); only regular files can be adopted", cur.dest)
	case directory:
		return Adoption{}, errors.New("is a directory; tilde manages files, so adopt the files inside it one by one")
	case other:
		return Adoption{}, errors.New("is not a regular file")
	}
	if d, _, err := observe(dest); err != nil {
		return Adoption{}, err
	} else if d.kind != absent {
		return Adoption{}, fmt.Errorf("the repo already has %s", destRel)
	}
	return Adoption{Rel: rel, Target: target, Dest: dest, DestRel: destRel, expect: cur}, nil
}

// ExecuteAdopt moves the file into the repo, deploys it back, and adds it to
// the manifest. If anything changed since NewAdoption it does nothing.
func ExecuteAdopt(a Adoption, home string) error {
	if cur, _, err := observe(a.Target); err != nil || cur != a.expect {
		return fmt.Errorf("%w: %s", ErrChanged, TildePath(a.Target, home))
	}
	if d, _, err := observe(a.Dest); err != nil || d.kind != absent {
		return fmt.Errorf("%w: %s", ErrChanged, a.Dest)
	}
	if err := os.MkdirAll(filepath.Dir(a.Dest), 0o755); err != nil {
		return err
	}
	if err := moveFile(a.Target, a.Dest); err != nil {
		return fmt.Errorf("moving into the repo: %w", err)
	}

	var err error
	if a.Mode == resolve.Copy {
		var tmp string
		if tmp, err = stageCopy(a.Dest, filepath.Dir(a.Target)); err == nil {
			if err = os.Rename(tmp, a.Target); err != nil {
				os.Remove(tmp)
			}
		}
	} else {
		err = os.Symlink(a.Dest, a.Target)
	}
	if err != nil {
		if rerr := os.Rename(a.Dest, a.Target); rerr != nil {
			return fmt.Errorf("deploying back: %v; the file is now at %s", err, a.Dest)
		}
		return fmt.Errorf("deploying back: %w (the file was put back)", err)
	}

	m, err := ReadManifest(home)
	if err != nil {
		return err
	}
	return WriteManifest(home, append(m, a.Rel))
}

// moveFile renames src to dst, falling back to copy-and-remove across
// filesystems.
func moveFile(src, dst string) error {
	err := os.Rename(src, dst)
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	tmp, err := stageCopy(src, filepath.Dir(dst))
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Remove(src)
}
