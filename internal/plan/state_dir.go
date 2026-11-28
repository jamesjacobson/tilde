package plan

import (
	"bufio"
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// StateDir is tilde's state directory relative to $HOME (DESIGN.md: Safety).
const StateDir = ".local/state/tilde"

// ManifestPath returns the path of the managed-targets manifest.
func ManifestPath(home string) string {
	return filepath.Join(home, filepath.FromSlash(StateDir), "managed")
}

// BackupRoot returns the directory that holds timestamped backups.
func BackupRoot(home string) string {
	return filepath.Join(home, filepath.FromSlash(StateDir), "backup")
}

// ReadManifest returns the targets recorded by the last successful apply,
// relative to $HOME. A missing manifest returns nil and no error.
func ReadManifest(home string) ([]string, error) {
	b, err := os.ReadFile(ManifestPath(home))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rels := []string{}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); line != "" {
			rels = append(rels, line)
		}
	}
	return rels, sc.Err()
}

// WriteManifest atomically replaces the manifest with the sorted rels. If the
// content would not change, the file is left untouched.
func WriteManifest(home string, rels []string) error {
	rels = slices.Clone(rels)
	slices.Sort(rels)
	rels = slices.Compact(rels)
	var b bytes.Buffer
	for _, r := range rels {
		b.WriteString(r)
		b.WriteByte('\n')
	}
	path := ManifestPath(home)
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, b.Bytes()) {
		return nil
	}
	return writeAtomic(path, b.Bytes(), 0o644)
}

// writeAtomic writes data to a temp file next to path and renames it over path.
func writeAtomic(path string, data []byte, perm fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".tilde-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, werr := f.Write(data)
	cerr := f.Close()
	if err := errors.Join(werr, cerr, os.Chmod(tmp, perm)); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
