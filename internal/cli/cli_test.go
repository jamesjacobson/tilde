package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// testHost is written to ~/.config/tilde/host so tests don't depend on the
// machine's host name.
const testHost = "testhost"

// tenv is a temp $HOME with a repo at ~/.dotfiles.
type tenv struct {
	t          *testing.T
	home, repo string
}

func newEnv(t *testing.T) *tenv {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TILDE_DIR", "")
	e := &tenv{t: t, home: home, repo: filepath.Join(home, ".dotfiles")}
	e.write(filepath.Join(home, ".config/tilde/host"), testHost+"\n", 0o644)
	must(t, os.MkdirAll(e.repo, 0o755))
	return e
}

// src writes a repo file at a repo-relative path.
func (e *tenv) src(rel, content string) string {
	p := filepath.Join(e.repo, filepath.FromSlash(rel))
	e.write(p, content, 0o644)
	return p
}

// path returns the absolute path of a $HOME-relative target.
func (e *tenv) path(rel string) string { return filepath.Join(e.home, filepath.FromSlash(rel)) }

func (e *tenv) write(p, content string, perm os.FileMode) {
	e.t.Helper()
	must(e.t, os.MkdirAll(filepath.Dir(p), 0o755))
	must(e.t, os.WriteFile(p, []byte(content), perm))
	must(e.t, os.Chmod(p, perm))
}

func (e *tenv) readlink(rel string) string {
	dest, _ := os.Readlink(e.path(rel))
	return dest
}

func (e *tenv) read(p string) string {
	b, _ := os.ReadFile(p)
	return string(b)
}

type result struct {
	code     int
	out, err string
}

func (r result) String() string {
	return fmt.Sprintf("exit %d\nstdout:\n%sstderr:\n%s", r.code, r.out, r.err)
}

// run runs tilde non-interactively with empty stdin.
func run(args ...string) result { return runIO("", false, args...) }

func runIO(stdin string, interactive bool, args ...string) result {
	var o, e bytes.Buffer
	code := Run(args, IO{In: strings.NewReader(stdin), Out: &o, Err: &e, Interactive: interactive})
	return result{code, o.String(), e.String()}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// --- top-level CLI ---

func listedCommands(usage string) []string {
	_, section, ok := strings.Cut(usage, "Commands:\n")
	if !ok {
		return nil
	}
	section, _, _ = strings.Cut(section, "\n\n")
	re := regexp.MustCompile(`(?m)^  (\S+)`)
	var names []string
	for _, m := range re.FindAllStringSubmatch(section, -1) {
		names = append(names, m[1])
	}
	return names
}

func TestHelpListsExactlyTheCommands(t *testing.T) {
	want := []string{"init", "plan", "apply", "adopt", "which"}
	for _, arg := range []string{"--help", "-h", "help"} {
		r := run(arg)
		if r.code != 0 {
			t.Errorf("tilde %s: %v", arg, r)
		}
		if got := listedCommands(r.out); !slices.Equal(got, want) {
			t.Errorf("tilde %s lists %v, want %v", arg, got, want)
		}
		if n := strings.Count(r.out, "Usage:"); n != 1 {
			t.Errorf("tilde %s printed usage %d times", arg, n)
		}
	}
}

func TestUnknownCommandExits1WithUsage(t *testing.T) {
	r := run("bogus")
	if r.code != 1 || r.out != "" || !strings.Contains(r.err, `unknown command "bogus"`) || !strings.Contains(r.err, "Usage: tilde") {
		t.Errorf("%v", r)
	}
	if r := run(); r.code != 1 || !strings.Contains(r.err, "Usage: tilde") {
		t.Errorf("no args: %v", r)
	}
}

func TestSubcommandHelp(t *testing.T) {
	for _, c := range []string{"init", "plan", "apply", "adopt", "which"} {
		r := run(c, "-h")
		if r.code != 0 || !strings.Contains(r.err, "Usage: tilde "+c) {
			t.Errorf("%s -h: %v", c, r)
		}
	}
}

func TestMissingRepo(t *testing.T) {
	e := newEnv(t)
	must(t, os.Remove(e.repo))
	for _, c := range []string{"plan", "apply"} {
		r := run(c)
		if r.code != 1 || !strings.Contains(r.err, "no dotfiles repo at ~/.dotfiles") {
			t.Errorf("%s: %v", c, r)
		}
	}
}

func TestBadConfigIsError(t *testing.T) {
	e := newEnv(t)
	e.src("tilde.toml", "cpy = []\n")
	if r := run("plan"); r.code != 1 || !strings.Contains(r.err, "cpy") {
		t.Errorf("%v", r)
	}
}
