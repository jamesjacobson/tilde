package plan

import (
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
	"syscall"
)

type fileKind int

const (
	absent fileKind = iota
	symlink
	regular
	directory
	other
)

// state is what was observed at a path: enough to tell, at execution time,
// whether anything changed since planning (DESIGN.md: Safety 1).
type state struct {
	kind fileKind
	dest string      // symlink destination
	perm fs.FileMode // regular file permission bits
	sum  [sha256.Size]byte
}

// observe lstats path and, for a regular file, hashes its content. It never
// follows a symlink at path itself.
func observe(path string) (state, []byte, error) {
	fi, err := os.Lstat(path)
	// ENOTDIR: an ancestor is a file, so nothing can exist at path.
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return state{kind: absent}, nil, nil
	}
	if err != nil {
		return state{}, nil, err
	}
	switch m := fi.Mode(); {
	case m&fs.ModeSymlink != 0:
		dest, err := os.Readlink(path)
		if err != nil {
			return state{}, nil, err
		}
		return state{kind: symlink, dest: dest}, nil, nil
	case m.IsRegular():
		b, err := os.ReadFile(path)
		if err != nil {
			return state{}, nil, err
		}
		return state{kind: regular, perm: m.Perm(), sum: sha256.Sum256(b)}, b, nil
	case m.IsDir():
		return state{kind: directory}, nil, nil
	default:
		return state{kind: other}, nil, nil
	}
}
