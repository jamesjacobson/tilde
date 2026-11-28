package resolve

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolveFixtureRepo(t *testing.T) {
	repo := t.TempDir()
	home := t.TempDir()
	writeFile(t, filepath.Join(repo, "home", ".zshrc"))
	writeFile(t, filepath.Join(repo, "home", ".config", "nvim", "init.lua"))
	// Outside the layer directories: never deployed.
	writeFile(t, filepath.Join(repo, "README.md"))

	pairs, err := Resolve(repo, home)
	if err != nil {
		t.Fatal(err)
	}
	want := []Pair{
		{
			Rel:    ".config/nvim/init.lua",
			Source: filepath.Join(repo, "home", ".config", "nvim", "init.lua"),
			Target: filepath.Join(home, ".config", "nvim", "init.lua"),
		},
		{
			Rel:    ".zshrc",
			Source: filepath.Join(repo, "home", ".zshrc"),
			Target: filepath.Join(home, ".zshrc"),
		},
	}
	if !slices.Equal(pairs, want) {
		t.Fatalf("got  %+v\nwant %+v", pairs, want)
	}
	for _, p := range pairs {
		if fi, err := os.Stat(p.Source); err != nil || fi.IsDir() {
			t.Errorf("source %s is not a file (err=%v)", p.Source, err)
		}
	}
}

func TestResolveSkipsSymlinksAndDoesNotFollowThem(t *testing.T) {
	repo := t.TempDir()
	home := t.TempDir()
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "secret"))
	writeFile(t, filepath.Join(repo, "home", ".zshrc"))
	if err := os.Symlink(outside, filepath.Join(repo, "home", ".linkdir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".zshrc", filepath.Join(repo, "home", ".linkfile")); err != nil {
		t.Fatal(err)
	}

	pairs, err := Resolve(repo, home)
	if err != nil {
		t.Fatal(err)
	}
	if len(pairs) != 1 || pairs[0].Rel != ".zshrc" {
		t.Fatalf("got %+v, want only .zshrc", pairs)
	}
}

func TestResolveNoHomeLayer(t *testing.T) {
	pairs, err := Resolve(t.TempDir(), t.TempDir())
	if err != nil || len(pairs) != 0 {
		t.Fatalf("got %v, %v; want no pairs, no error", pairs, err)
	}
}

func TestResolveDoesNotWrite(t *testing.T) {
	repo := t.TempDir()
	home := t.TempDir()
	writeFile(t, filepath.Join(repo, "home", ".config", "nvim", "init.lua"))
	if _, err := Resolve(repo, home); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("home was modified: %v", entries)
	}
}
