// Package resolve maps files in a dotfiles repo to their target paths in
// $HOME. It never writes to the filesystem.
package resolve

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// BaseLayer is the repo directory that mirrors $HOME on every host.
const BaseLayer = "home"

// Pair maps one source file in the repo to one target path in $HOME.
type Pair struct {
	Rel    string // path relative to the layer root and to $HOME, slash-separated
	Source string // absolute path of the file in the repo
	Target string // absolute path in $HOME
}

// Resolve walks repoDir/home and returns a Pair for every regular file in it,
// in lexical order. Symlinks are never followed, so a symlinked directory is
// not descended into. Directories and non-regular files (symlinks, devices,
// sockets) are never returned as targets. A repo without a home/ directory
// yields no pairs and no error.
func Resolve(repoDir, homeDir string) ([]Pair, error) {
	repoDir, err := filepath.Abs(repoDir)
	if err != nil {
		return nil, err
	}
	homeDir, err = filepath.Abs(homeDir)
	if err != nil {
		return nil, err
	}
	root := filepath.Join(repoDir, BaseLayer)

	if _, err := os.Lstat(root); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	var pairs []Pair
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		pairs = append(pairs, Pair{
			Rel:    filepath.ToSlash(rel),
			Source: path,
			Target: filepath.Join(homeDir, rel),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return pairs, nil
}
