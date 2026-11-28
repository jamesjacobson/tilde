package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jamesjacobson/tilde/internal/platform"
)

// bareRepo makes a bare git repo whose only commit holds home/.zshrc and
// returns its file:// URL.
func bareRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	work := t.TempDir()
	p := filepath.Join(work, "home", ".zshrc")
	must(t, os.MkdirAll(filepath.Dir(p), 0o755))
	must(t, os.WriteFile(p, []byte("# zshrc\n"), 0o644))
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

// initEnv is a temp $HOME without a repo.
func initEnv(t *testing.T) *tenv {
	e := newEnv(t)
	must(t, os.Remove(e.repo))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	return e
}

func TestInitClonesThenApplies(t *testing.T) {
	url := bareRepo(t)
	e := initEnv(t)

	r := run("init", url, "--yes")
	if r.code != 0 {
		t.Fatalf("%v", r)
	}
	if fi, err := os.Stat(filepath.Join(e.repo, ".git")); err != nil || !fi.IsDir() {
		t.Fatalf("~/.dotfiles/.git missing: %v", err)
	}
	if got, want := e.readlink(".zshrc"), filepath.Join(e.repo, "home", ".zshrc"); got != want {
		t.Errorf("readlink ~/.zshrc = %q, want %q", got, want)
	}
	if _, err := os.Stat(e.path(platform.DirFile)); err == nil {
		t.Error("default init wrote ~/.config/tilde/dir")
	}

	r = run("init", url)
	if r.code != 1 || !strings.Contains(r.err, "already exists") {
		t.Errorf("second init: %v", r)
	}
}

func TestInitWithoutYesNonInteractive(t *testing.T) {
	url := bareRepo(t)
	e := initEnv(t)
	r := run("init", url)
	if r.code != 1 || !strings.Contains(r.out, "link ~/.zshrc") || !strings.Contains(r.err, "refusing to apply without --yes") {
		t.Errorf("%v", r)
	}
	if _, err := os.Stat(filepath.Join(e.repo, ".git")); err != nil {
		t.Error("repo not cloned")
	}
}

func TestInitDirRecorded(t *testing.T) {
	url := bareRepo(t)
	e := initEnv(t)
	dots := filepath.Join(e.home, "dots")

	if r := run("init", url, "--dir", dots, "--yes"); r.code != 0 {
		t.Fatalf("%v", r)
	}
	if got := strings.TrimSpace(e.read(e.path(platform.DirFile))); got != dots {
		t.Errorf("dir file = %q, want %q", got, dots)
	}
	if got := e.readlink(".zshrc"); got != filepath.Join(dots, "home", ".zshrc") {
		t.Errorf("readlink = %q", got)
	}
	// A later plan with no flags uses the recorded repo.
	e.write(filepath.Join(dots, "home", ".new"), "n", 0o644)
	if r := run("plan"); r.code != 2 || !strings.Contains(r.out, "link ~/.new -> home/.new") {
		t.Errorf("plan: %v", r)
	}
}

func TestInitUsage(t *testing.T) {
	initEnv(t)
	for _, args := range [][]string{{"init"}, {"init", "a", "b"}} {
		if r := run(args...); r.code != 1 || !strings.Contains(r.err, "usage: tilde init") {
			t.Errorf("%v: %v", args, r)
		}
	}
}

func TestInitNoGit(t *testing.T) {
	initEnv(t)
	t.Setenv("PATH", t.TempDir())
	if r := run("init", "file:///nowhere"); r.code != 1 || !strings.Contains(r.err, "git is required") {
		t.Errorf("%v", r)
	}
}
