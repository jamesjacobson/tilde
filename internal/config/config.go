// Package config loads the optional repo-root tilde.toml.
// See DESIGN.md: Repo layout.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/jamesjacobson/tilde/internal/glob"
)

// FileName is the config file at the repo root.
const FileName = "tilde.toml"

// Config is the parsed tilde.toml. The zero value is the default.
type Config struct {
	// Copy lists repo-relative globs (layer included, e.g. "home/.ssh/config")
	// for sources that are copied instead of symlinked.
	Copy glob.Set
	// Ignore lists repo-relative globs that are never deployed, in addition
	// to the built-in ignores.
	Ignore glob.Set
}

type file struct {
	Copy   []string `toml:"copy"`
	Ignore []string `toml:"ignore"`
}

// Load reads repo/tilde.toml. A missing file yields the default Config.
// Unknown keys, wrong types and invalid globs are errors.
func Load(repo string) (Config, error) {
	path := filepath.Join(repo, FileName)
	var f file
	md, err := toml.DecodeFile(path, &f)
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", FileName, err)
	}
	if und := md.Undecoded(); len(und) > 0 {
		keys := make([]string, len(und))
		for i, k := range und {
			keys[i] = k.String()
		}
		return Config{}, fmt.Errorf("%s: unknown key(s): %s (allowed: copy, ignore)", FileName, strings.Join(keys, ", "))
	}

	var c Config
	if c.Copy, err = glob.CompileAll(f.Copy); err != nil {
		return Config{}, fmt.Errorf("%s: copy: %w", FileName, err)
	}
	if c.Ignore, err = glob.CompileAll(f.Ignore); err != nil {
		return Config{}, fmt.Errorf("%s: ignore: %w", FileName, err)
	}
	return c, nil
}
