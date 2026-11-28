// Package platform detects the OS, the host name and the repo location.
// See DESIGN.md: Precedence and resolution.
package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// DefaultRepoDir is the repo location relative to $HOME.
const DefaultRepoDir = ".dotfiles"

// Config files under $HOME.
const (
	HostFile = ".config/tilde/host" // overrides the detected host name
	DirFile  = ".config/tilde/dir"  // repo path recorded by tilde init --dir
)

// OS returns the OS layer name for the running system.
func OS() (string, error) { return detectOS(runtime.GOOS) }

func detectOS(goos string) (string, error) {
	switch goos {
	case "darwin", "linux":
		return goos, nil
	}
	return "", fmt.Errorf("unsupported OS: %s", goos)
}

// Host returns the host layer name: the trimmed contents of ~/.config/tilde/host
// if it exists and is non-empty, otherwise the short host name.
func Host(home string) (string, error) { return detectHost(home, os.Hostname) }

func detectHost(home string, hostname func() (string, error)) (string, error) {
	path := filepath.Join(home, HostFile)
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	name, source := strings.TrimSpace(string(b)), path
	if name == "" {
		h, err := hostname()
		if err != nil {
			return "", fmt.Errorf("detecting host name: %w", err)
		}
		name, _, _ = strings.Cut(strings.TrimSpace(h), ".")
		source = "hostname"
		if name == "" {
			return "", errors.New("host name is empty; write one to ~/" + HostFile)
		}
	}
	if strings.ContainsRune(name, '/') || name == "." || name == ".." {
		return "", fmt.Errorf("invalid host name %q (from %s)", name, source)
	}
	return name, nil
}

// RepoDir resolves the repo path: flagDir, then $TILDE_DIR, then the path
// recorded in ~/.config/tilde/dir, then ~/.dotfiles. The result is absolute.
func RepoDir(flagDir, home string) (string, error) {
	dir := flagDir
	if dir == "" {
		dir = os.Getenv("TILDE_DIR")
	}
	if dir == "" {
		b, err := os.ReadFile(filepath.Join(home, DirFile))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		dir = strings.TrimSpace(string(b))
	}
	if dir == "" {
		dir = filepath.Join(home, DefaultRepoDir)
	}
	dir = ExpandHome(dir, home)
	return filepath.Abs(dir)
}

// RecordRepoDir writes dir to ~/.config/tilde/dir so later commands find it.
// Recording the default location is a no-op.
func RecordRepoDir(dir, home string) error {
	if filepath.Clean(dir) == filepath.Join(home, DefaultRepoDir) {
		return nil
	}
	path := filepath.Join(home, DirFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(dir+"\n"), 0o644)
}

// ExpandHome replaces a leading "~" or "~/" in path with home.
func ExpandHome(path, home string) string {
	if path == "~" {
		return home
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return filepath.Join(home, rest)
	}
	return path
}
