package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// bareRepo makes a bare git repo whose only commit holds home/.zshrc and
// returns its file:// URL.
func bareRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	work := t.TempDir()
	fixtureRepo(t, work)
	bare := filepath.Join(t.TempDir(), "dotfiles.git")
	for _, args := range [][]string{
		{"-C", work, "init", "-q"},
		{"-C", work, "add", "-A"},
		{"-C", work, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "init"},
		{"clone", "-q", "--bare", work, bare},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return "file://" + bare
}

func TestInitClonesThenApplies(t *testing.T) {
	url := bareRepo(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	code, out, errOut := run("init", url)
	if code != 0 {
		t.Fatalf("init: exit %d\n%s%s", code, out, errOut)
	}
	repo := filepath.Join(home, ".dotfiles")
	if fi, err := os.Stat(filepath.Join(repo, ".git")); err != nil || !fi.IsDir() {
		t.Fatalf("~/.dotfiles/.git missing: %v", err)
	}
	dest, err := os.Readlink(filepath.Join(home, ".zshrc"))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(repo, "home", ".zshrc"); dest != want {
		t.Errorf("readlink ~/.zshrc = %q, want %q", dest, want)
	}

	code, _, errOut = run("init", url)
	if code != 1 || !strings.Contains(errOut, "already exists") {
		t.Errorf("second init: exit %d, stderr %q; want 1 and 'already exists'", code, errOut)
	}
}

func TestInitDirFlagAfterURL(t *testing.T) {
	url := bareRepo(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo := filepath.Join(t.TempDir(), "dots")

	if code, out, errOut := run("init", url, "--dir", repo); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if dest, _ := os.Readlink(filepath.Join(home, ".zshrc")); dest != filepath.Join(repo, "home", ".zshrc") {
		t.Errorf("readlink ~/.zshrc = %q", dest)
	}
}

func TestInitUsage(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, args := range [][]string{{"init"}, {"init", "a", "b"}} {
		if code, _, errOut := run(args...); code != 1 || !strings.Contains(errOut, "usage: tilde init") {
			t.Errorf("%v: exit %d, stderr %q", args, code, errOut)
		}
	}
}
