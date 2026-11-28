package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jamesjacobson/tilde/internal/plan"
)

func TestWhich(t *testing.T) {
	e := newEnv(t)
	e.src("home/.gitconfig", "base")
	e.src("host/"+testHost+"/.gitconfig", "host")
	e.src("host/other/.gitconfig", "other")

	for _, arg := range []string{"~/.gitconfig", e.path(".gitconfig")} {
		r := run("which", arg)
		want := "~/.gitconfig <- host/" + testHost + "/.gitconfig (link)\n  overrides home/.gitconfig\n"
		if r.code != 0 || r.out != want {
			t.Errorf("which %s: %v\nwant:\n%s", arg, r, want)
		}
	}

	if r := run("which", "~/nope"); r.code != 1 || !strings.Contains(r.err, "not managed") {
		t.Errorf("unmanaged: %v", r)
	}
	if r := run("which", "/etc/passwd"); r.code != 1 || !strings.Contains(r.err, "not inside $HOME") {
		t.Errorf("outside home: %v", r)
	}
}

func TestWhichCopyMode(t *testing.T) {
	e := newEnv(t)
	e.src("tilde.toml", `copy = ["home/.ssh/config"]`+"\n")
	e.src("home/.ssh/config", "x")
	if r := run("which", "~/.ssh/config"); r.code != 0 || r.out != "~/.ssh/config <- home/.ssh/config (copy)\n" {
		t.Errorf("%v", r)
	}
}

func TestAdopt(t *testing.T) {
	e := newEnv(t)
	e.write(e.path(".zshrc"), "original\n", 0o640)

	r := run("adopt", "~/.zshrc", "--yes")
	if r.code != 0 {
		t.Fatalf("%v", r)
	}
	dest := filepath.Join(e.repo, "home", ".zshrc")
	if e.read(dest) != "original\n" || e.readlink(".zshrc") != dest {
		t.Errorf("repo %q, link %q", e.read(dest), e.readlink(".zshrc"))
	}
	if fi, _ := os.Stat(dest); fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v not preserved", fi.Mode())
	}
	if got := e.read(plan.ManifestPath(e.home)); got != ".zshrc\n" {
		t.Errorf("manifest %q", got)
	}
	if r := run("plan"); r.code != 0 {
		t.Errorf("plan after adopt: %v", r)
	}
}

func TestAdoptRejects(t *testing.T) {
	e := newEnv(t)
	must(t, os.Mkdir(e.path(".config/x"), 0o755))
	src := e.src("home/.linked", "l")
	run("apply", "--yes")
	e.src("home/.inrepo", "r")
	e.write(e.path(".inrepo"), "mine", 0o644)
	e.write(e.path(".vimrc.swp"), "swap", 0o644)
	e.src("host/"+testHost+"/.hostonly", "h")
	e.write(e.path(".hostonly"), "mine", 0o644)
	outside := filepath.Join(filepath.Dir(e.home), "x")

	for _, tc := range []struct{ arg, want string }{
		{"~/.config/x", "is a directory"},
		{"~/../x", "not inside $HOME"},
		{outside, "not inside $HOME"},
		{"~/.linked", "is a symlink"},
		{"~/.inrepo", "~/.inrepo: the repo already has home/.inrepo"},
		{"~/.nothing", "does not exist"},
		{"~/.hostonly", "already provided by host/" + testHost + "/.hostonly"},
		{"~/.vimrc.swp", "would be ignored"},
		{"~/.dotfiles/home/.inrepo", "inside the repo"},
	} {
		r := run("adopt", tc.arg, "--yes")
		if r.code != 1 || !strings.Contains(r.err, tc.want) {
			t.Errorf("adopt %s: %v\nwant %q", tc.arg, r, tc.want)
		}
	}
	if e.readlink(".linked") != src || e.read(e.path(".inrepo")) != "mine" {
		t.Error("a rejected adopt changed something")
	}
}

func TestAdoptLayers(t *testing.T) {
	e := newEnv(t)
	e.write(e.path(".gitconfig.local"), "host-specific", 0o644)
	e.write(e.path(".osfile"), "os-specific", 0o644)

	if r := run("adopt", "~/.gitconfig.local", "--host", "--yes"); r.code != 0 {
		t.Fatalf("%v", r)
	}
	if e.read(filepath.Join(e.repo, "host", testHost, ".gitconfig.local")) != "host-specific" {
		t.Error("not in host layer")
	}
	if r := run("adopt", "~/.osfile", "--os", "--yes"); r.code != 0 {
		t.Fatalf("%v", r)
	}
	if e.read(filepath.Join(e.repo, "os", runtime.GOOS, ".osfile")) != "os-specific" {
		t.Error("not in os layer")
	}
	e.write(e.path(".both"), "b", 0o644)
	if r := run("adopt", "~/.both", "--os", "--host", "--yes"); r.code != 1 || !strings.Contains(r.err, "mutually exclusive") {
		t.Errorf("both flags: %v", r)
	}
}

func TestAdoptOverlayOverBase(t *testing.T) {
	// A file provided by home/ but replaced locally can be adopted into a
	// higher layer, which then wins.
	e := newEnv(t)
	e.src("home/.gitconfig", "base")
	e.write(e.path(".gitconfig"), "this host", 0o644)
	if r := run("adopt", "~/.gitconfig", "--host", "--yes"); r.code != 0 {
		t.Fatalf("%v", r)
	}
	if r := run("which", "~/.gitconfig"); !strings.Contains(r.out, "host/"+testHost+"/.gitconfig") {
		t.Errorf("%v", r)
	}
}

func TestAdoptConfirmation(t *testing.T) {
	e := newEnv(t)
	e.write(e.path(".zshrc"), "z", 0o644)
	if r := runIO("", false, "adopt", "~/.zshrc"); r.code != 1 || !strings.Contains(r.err, "without --yes") {
		t.Errorf("%v", r)
	}
	if r := runIO("n\n", true, "adopt", "~/.zshrc"); r.code != 1 || e.read(e.path(".zshrc")) != "z" {
		t.Errorf("%v", r)
	}
	if r := runIO("y\n", true, "adopt", "~/.zshrc"); r.code != 0 || e.readlink(".zshrc") == "" {
		t.Errorf("%v", r)
	}
}

func TestAdoptCopyMode(t *testing.T) {
	e := newEnv(t)
	e.src("tilde.toml", `copy = ["home/.ssh/config"]`+"\n")
	e.write(e.path(".ssh/config"), "Host *\n", 0o600)
	if r := run("adopt", "~/.ssh/config", "--yes"); r.code != 0 || !strings.Contains(r.out, "copy ~/.ssh/config") {
		t.Fatalf("%v", r)
	}
	fi, _ := os.Lstat(e.path(".ssh/config"))
	if !fi.Mode().IsRegular() || fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
}

func TestAdoptSecretGuardrail(t *testing.T) {
	e := newEnv(t)
	e.write(e.path(".ssh/id_ed25519"), "PRIVATE", 0o600)
	r := run("adopt", "~/.ssh/id_ed25519", "--yes")
	if r.code != 1 || !strings.Contains(r.err, "looks like a secret") || !strings.Contains(r.err, "use --force") {
		t.Errorf("%v", r)
	}
	if r := run("adopt", "~/.ssh/id_ed25519", "--force", "--yes"); r.code != 0 {
		t.Errorf("--force: %v", r)
	}
}

func TestLooksSecret(t *testing.T) {
	for rel, want := range map[string]bool{
		".ssh/id_ed25519":     true,
		".ssh/id_rsa":         true,
		".ssh/id_ed25519.pub": false,
		".ssh/config":         false,
		"certs/server.pem":    true,
		"x.key":               true,
		".env":                true,
		"proj/.env.local":     true,
		".netrc":              true,
		".aws/credentials":    true,
		".aws/config":         false,
		".gnupg/pubring.kbx":  true,
		".zshrc":              false,
		".config/git/config":  false,
		".environment":        false,
		"keyboard.conf":       false,
	} {
		if _, got := looksSecret(rel); got != want {
			t.Errorf("looksSecret(%q) = %v, want %v", rel, got, want)
		}
	}
}
