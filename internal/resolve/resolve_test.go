package resolve

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jamesjacobson/tilde/internal/glob"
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

// repoWith creates a repo containing the given repo-relative files.
func repoWith(t *testing.T, files ...string) string {
	t.Helper()
	repo := t.TempDir()
	for _, f := range files {
		writeFile(t, filepath.Join(repo, filepath.FromSlash(f)))
	}
	return repo
}

func rels(r Result) []string {
	var out []string
	for _, e := range r.Entries {
		out = append(out, e.Rel)
	}
	return out
}

func mustResolve(t *testing.T, repo, home string, opt Options) Result {
	t.Helper()
	r, err := Resolve(repo, home, opt)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestResolveFixtureRepo(t *testing.T) {
	repo := repoWith(t, "home/.zshrc", "home/.config/nvim/init.lua", "README.md")
	home := t.TempDir()

	r := mustResolve(t, repo, home, Options{})
	want := []Entry{
		{
			Rel:       ".config/nvim/init.lua",
			Target:    filepath.Join(home, ".config", "nvim", "init.lua"),
			Source:    filepath.Join(repo, "home", ".config", "nvim", "init.lua"),
			SourceRel: "home/.config/nvim/init.lua",
		},
		{
			Rel:       ".zshrc",
			Target:    filepath.Join(home, ".zshrc"),
			Source:    filepath.Join(repo, "home", ".zshrc"),
			SourceRel: "home/.zshrc",
		},
	}
	if !slices.EqualFunc(r.Entries, want, entryEqual) {
		t.Fatalf("got  %+v\nwant %+v", r.Entries, want)
	}
	if len(r.Problems) != 0 {
		t.Errorf("unexpected problems: %v", r.Problems)
	}
}

func entryEqual(a, b Entry) bool {
	return a.Rel == b.Rel && a.Target == b.Target && a.Source == b.Source &&
		a.SourceRel == b.SourceRel && slices.Equal(a.Overridden, b.Overridden) && a.Mode == b.Mode
}

func TestPrecedence(t *testing.T) {
	repo := repoWith(t,
		"home/.gitconfig", "os/darwin/.gitconfig", "host/mbp/.gitconfig",
		"os/linux/.only-linux", "host/other-host/.only-other",
	)
	home := t.TempDir()
	for _, tc := range []struct {
		os, host, want string
		overridden     []string
	}{
		{"darwin", "mbp", "host/mbp/.gitconfig", []string{"os/darwin/.gitconfig", "home/.gitconfig"}},
		{"darwin", "other", "os/darwin/.gitconfig", []string{"home/.gitconfig"}},
		{"linux", "other", "home/.gitconfig", nil},
	} {
		r := mustResolve(t, repo, home, Options{OS: tc.os, Host: tc.host})
		e, ok := r.Lookup(".gitconfig")
		if !ok {
			t.Fatalf("(%s,%s): .gitconfig not resolved", tc.os, tc.host)
		}
		if e.SourceRel != tc.want || !slices.Equal(e.Overridden, tc.overridden) {
			t.Errorf("(%s,%s): got %s overriding %v; want %s overriding %v",
				tc.os, tc.host, e.SourceRel, e.Overridden, tc.want, tc.overridden)
		}
		for _, rel := range rels(r) {
			if rel == ".only-other" || (tc.os != "linux" && rel == ".only-linux") {
				t.Errorf("(%s,%s): unexpected target %s from another layer", tc.os, tc.host, rel)
			}
		}
	}
}

func TestIgnoresAndNonLayerFiles(t *testing.T) {
	repo := repoWith(t,
		"home/.DS_Store", "home/.zshrc", "README.md", "Brewfile", "bootstrap.sh",
		"os/linux/.DS_Store", "home/.vim/.git/HEAD", "home/.vimrc.swp", "home/.config/x~",
	)
	writeConfig(t, repo, "")
	r := mustResolve(t, repo, t.TempDir(), Options{OS: "linux", Host: "h"})
	if got := rels(r); !slices.Equal(got, []string{".zshrc"}) {
		t.Errorf("got %v, want only .zshrc", got)
	}
}

func writeConfig(t *testing.T, repo, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, "tilde.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConfigIgnore(t *testing.T) {
	repo := repoWith(t, "home/.vimrc.bak", "os/linux/x.bak", "home/.zshrc", "home/.DS_Store",
		"home/.cache/a", "home/.cache/b/c")
	ign, err := glob.CompileAll([]string{"**/*.bak", "home/.cache"})
	if err != nil {
		t.Fatal(err)
	}
	r := mustResolve(t, repo, t.TempDir(), Options{OS: "linux", Ignore: ign})
	if got := rels(r); !slices.Equal(got, []string{".zshrc"}) {
		t.Errorf("got %v, want only .zshrc", got)
	}
}

func TestTemplatesWarned(t *testing.T) {
	repo := repoWith(t, "home/foo.tmpl", "home/.zshrc")
	r := mustResolve(t, repo, t.TempDir(), Options{})
	if got := rels(r); !slices.Equal(got, []string{".zshrc"}) {
		t.Errorf("got %v", got)
	}
	if len(r.Problems) != 1 || r.Problems[0].Error || r.Problems[0].Path != "home/foo.tmpl" {
		t.Errorf("problems = %v, want one warning for home/foo.tmpl", r.Problems)
	}
}

func TestSymlinksWarnedNotFollowed(t *testing.T) {
	repo := repoWith(t, "home/.zshrc")
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "secret"))
	must(t, os.Symlink(outside, filepath.Join(repo, "home", ".linkdir")))
	must(t, os.Symlink(".zshrc", filepath.Join(repo, "home", ".linkfile")))

	r := mustResolve(t, repo, t.TempDir(), Options{})
	if got := rels(r); !slices.Equal(got, []string{".zshrc"}) {
		t.Fatalf("got %v, want only .zshrc", got)
	}
	if len(r.Problems) != 2 {
		t.Fatalf("problems = %v, want 2 symlink warnings", r.Problems)
	}
	for _, p := range r.Problems {
		if p.Error || !strings.Contains(p.Msg, "symlink") {
			t.Errorf("unexpected problem %v", p)
		}
	}
}

func TestFileDirCollisionAcrossLayers(t *testing.T) {
	repo := repoWith(t, "home/.config/foo", "host/h/.config/foo/bar", "home/.ok")
	r := mustResolve(t, repo, t.TempDir(), Options{Host: "h"})
	if got := rels(r); !slices.Equal(got, []string{".ok"}) {
		t.Errorf("got %v, want only .ok", got)
	}
	errs := 0
	for _, p := range r.Problems {
		if p.Error {
			errs++
		}
	}
	if errs != 2 {
		t.Errorf("problems = %v, want 2 errors", r.Problems)
	}
}

func TestCopyIsStickyAcrossLayers(t *testing.T) {
	repo := repoWith(t, "home/.ssh/config", "host/h/.ssh/config", "home/.zshrc")
	cp, _ := glob.CompileAll([]string{"home/.ssh/config"})
	r := mustResolve(t, repo, t.TempDir(), Options{Host: "h", Copy: cp})
	e, _ := r.Lookup(".ssh/config")
	if e.SourceRel != "host/h/.ssh/config" || e.Mode != Copy {
		t.Errorf("got %s mode %v, want host overlay in copy mode", e.SourceRel, e.Mode)
	}
	if z, _ := r.Lookup(".zshrc"); z.Mode != Link {
		t.Errorf(".zshrc mode %v, want link", z.Mode)
	}
}

func TestResolveNoLayers(t *testing.T) {
	r := mustResolve(t, t.TempDir(), t.TempDir(), Options{OS: "linux", Host: "h"})
	if len(r.Entries) != 0 || len(r.Problems) != 0 {
		t.Fatalf("got %+v; want nothing", r)
	}
}

func TestUnreadableDirIsError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read everything")
	}
	repo := repoWith(t, "home/.zshrc", "home/.secret/x")
	dir := filepath.Join(repo, "home", ".secret")
	must(t, os.Chmod(dir, 0))
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	r := mustResolve(t, repo, t.TempDir(), Options{})
	if len(r.Problems) != 1 || !r.Problems[0].Error {
		t.Errorf("problems = %v, want 1 error", r.Problems)
	}
}

func TestResolveDoesNotWrite(t *testing.T) {
	repo := repoWith(t, "home/.config/nvim/init.lua")
	home := t.TempDir()
	mustResolve(t, repo, home, Options{})
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("home was modified: %v", entries)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestIgnored(t *testing.T) {
	ign, _ := glob.CompileAll([]string{"home/.cache"})
	for p, want := range map[string]bool{
		"home/.zshrc": false, "home/.vimrc.swp": true, "home/.vim/.git/HEAD": true,
		"home/.cache/x/y": true, "home/foo.tmpl": true, "host/h/.cache/x": false,
	} {
		if got := Ignored(p, ign); got != want {
			t.Errorf("Ignored(%q) = %v", p, got)
		}
	}
}
