package cli

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jamesjacobson/tilde/internal/plan"
)

var update = flag.Bool("update", false, "rewrite golden files")

func TestPlanClean(t *testing.T) {
	newEnv(t)
	r := run("plan")
	if r.code != 0 || r.out != "No changes.\n" {
		t.Errorf("%v", r)
	}
}

func TestPlanPendingLink(t *testing.T) {
	e := newEnv(t)
	e.src("home/.zshrc", "z")
	r := run("plan")
	if r.code != 2 || !strings.Contains(r.out, "link ~/.zshrc -> home/.zshrc") {
		t.Errorf("%v", r)
	}
	if _, err := os.Lstat(e.path(".zshrc")); err == nil {
		t.Error("plan created a link")
	}
}

func TestPlanUnreadableSource(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores permissions")
	}
	e := newEnv(t)
	must(t, os.Chmod(e.src("home/.zshrc", "z"), 0))
	if r := run("plan"); r.code != 1 || !strings.Contains(r.out, "cannot read source") {
		t.Errorf("%v", r)
	}
}

func TestPlanGolden(t *testing.T) {
	e := newEnv(t)
	e.src("tilde.toml", `copy = ["home/.ssh/config"]`+"\n")
	e.src("home/.zshrc", "z\n")
	e.src("home/.ssh/config", "Host *\n")
	e.src("home/.vimrc", "set nu\n")
	e.src("home/.bashrc", "# repo\nalias ll='ls -l'\n")
	e.src("home/.profile", "p\n")
	e.src("home/foo.tmpl", "{{x}}\n")
	e.src("host/"+testHost+"/.gitconfig", "[user]\n")
	e.src("home/.stale", "s\n")
	must(t, os.Symlink("/elsewhere/.vimrc", e.path(".vimrc")))
	e.write(e.path(".bashrc"), "# mine\nalias ll='ls -l'\n", 0o644)
	must(t, os.Mkdir(e.path(".profile"), 0o755))
	must(t, os.Symlink(filepath.Join(e.repo, "home/.stale"), e.path(".stale")))
	e.write(plan.ManifestPath(e.home), ".stale\n", 0o644)
	must(t, os.Remove(filepath.Join(e.repo, "home/.stale")))

	r := run("plan")
	if r.code != 1 {
		t.Errorf("exit %d, want 1 (the plan has an error)", r.code)
	}
	got := strings.ReplaceAll(r.out, e.home, "$HOME")
	golden := filepath.Join("testdata", "plan.golden")
	if *update {
		must(t, os.MkdirAll("testdata", 0o755))
		must(t, os.WriteFile(golden, []byte(got), 0o644))
	}
	want, err := os.ReadFile(golden)
	must(t, err)
	if got != string(want) {
		t.Errorf("plan output differs from %s (run go test ./internal/cli -update):\n--- got\n%s--- want\n%s", golden, got, want)
	}
}

func TestApplyConfirmation(t *testing.T) {
	e := newEnv(t)
	src := e.src("home/.zshrc", "z")

	r := runIO("n\n", true, "apply")
	if r.code != 1 || !strings.Contains(r.out, "Apply these changes? [y/N]") || !strings.Contains(r.out, "Aborted") {
		t.Errorf("answer n: %v", r)
	}
	if _, err := os.Lstat(e.path(".zshrc")); err == nil {
		t.Fatal("answer n changed the filesystem")
	}

	r = runIO("", false, "apply")
	if r.code != 1 || !strings.Contains(r.err, "refusing to apply without --yes") {
		t.Errorf("non-interactive: %v", r)
	}

	r = runIO("y\n", true, "apply")
	if r.code != 0 || e.readlink(".zshrc") != src {
		t.Errorf("answer y: %v", r)
	}

	// --yes prints the plan and applies without asking.
	must(t, os.Remove(e.path(".zshrc")))
	r = run("apply", "--yes")
	if r.code != 0 || !strings.Contains(r.out, "link ~/.zshrc -> home/.zshrc") || strings.Contains(r.out, "[y/N]") {
		t.Errorf("--yes: %v", r)
	}
	if e.readlink(".zshrc") != src {
		t.Error("--yes did not link")
	}

	// Nothing to do: no prompt, success.
	if r = run("apply"); r.code != 0 || !strings.Contains(r.out, "No changes.") {
		t.Errorf("clean: %v", r)
	}
}

func TestApplyIdempotent(t *testing.T) {
	e := newEnv(t)
	e.src("home/.zshrc", "z")
	e.src("home/.config/nvim/init.lua", "n")
	if r := run("apply", "--yes"); r.code != 0 || !strings.Contains(r.out, "Applied 2 changes.") {
		t.Fatalf("%v", r)
	}
	if r := run("apply", "--yes"); r.code != 0 || r.out != "No changes.\n" {
		t.Errorf("second apply: %v", r)
	}
}

func TestHostOverride(t *testing.T) {
	e := newEnv(t)
	e.src("home/.zshrc.local", "base")
	hostSrc := e.src("host/"+testHost+"/.zshrc.local", "host")
	e.src("host/other/.zshrc.local", "other")
	if r := run("apply", "--yes"); r.code != 0 {
		t.Fatalf("%v", r)
	}
	if got := e.readlink(".zshrc.local"); got != hostSrc {
		t.Errorf("readlink = %q, want host copy %q", got, hostSrc)
	}
}

func TestConflictBackedUp(t *testing.T) {
	e := newEnv(t)
	src := e.src("home/.bashrc", "# repo\n")
	e.write(e.path(".bashrc"), "X\n", 0o644)
	r := run("plan")
	if r.code != 2 || !strings.Contains(r.out, "Conflicts") || !strings.Contains(r.out, "-X\n") {
		t.Errorf("plan: %v", r)
	}
	r = run("apply", "--yes")
	if r.code != 0 || e.readlink(".bashrc") != src {
		t.Fatalf("apply: %v", r)
	}
	backups, _ := filepath.Glob(filepath.Join(plan.BackupRoot(e.home), "*", ".bashrc"))
	if len(backups) != 1 || e.read(backups[0]) != "X\n" {
		t.Errorf("backups = %v", backups)
	}
	if !strings.Contains(r.out, "backed up to ~/.local/state/tilde/backup/") {
		t.Errorf("backup not reported: %v", r)
	}
}

func TestTypeMismatchBlocksApply(t *testing.T) {
	e := newEnv(t)
	e.src("home/.zshrc", "z")
	e.src("home/.other", "o")
	must(t, os.Mkdir(e.path(".zshrc"), 0o755))
	if r := run("plan"); r.code != 1 || !strings.Contains(r.out, "~/.zshrc: is a directory") {
		t.Errorf("plan: %v", r)
	}
	r := run("apply", "--yes")
	if r.code != 1 || !strings.Contains(r.err, "refusing to apply") {
		t.Errorf("apply: %v", r)
	}
	if _, err := os.Lstat(e.path(".other")); err == nil {
		t.Error("apply changed a target despite errors")
	}
}

func TestManifest(t *testing.T) {
	e := newEnv(t)
	e.src("home/.a", "a")
	e.src("home/.b", "b")
	run("apply", "--yes")
	if got := e.read(plan.ManifestPath(e.home)); got != ".a\n.b\n" {
		t.Fatalf("manifest = %q", got)
	}
	e.src("home/.c", "c")
	before := e.read(plan.ManifestPath(e.home))
	runIO("n\n", true, "apply")
	if after := e.read(plan.ManifestPath(e.home)); after != before {
		t.Errorf("aborted apply changed the manifest: %q", after)
	}
}

func TestPrune(t *testing.T) {
	e := newEnv(t)
	foo := e.src("home/.foo", "f")
	e.src("tilde.toml", `copy = ["home/.cp"]`+"\n")
	cp := e.src("home/.cp", "c")
	run("apply", "--yes")
	must(t, os.Remove(foo))
	must(t, os.Remove(cp))

	r := run("plan")
	if r.code != 2 || !strings.Contains(r.out, "prune ~/.foo") || !strings.Contains(r.out, "~/.cp: no longer in the repo") {
		t.Fatalf("%v", r)
	}
	run("apply", "--yes")
	if _, err := os.Lstat(e.path(".foo")); err == nil {
		t.Error("~/.foo not pruned")
	}
	if e.read(e.path(".cp")) != "c" {
		t.Error("stale copy touched")
	}
}

func TestPruneLeavesReplacedFile(t *testing.T) {
	e := newEnv(t)
	foo := e.src("home/.foo", "f")
	run("apply", "--yes")
	must(t, os.Remove(foo))
	must(t, os.Remove(e.path(".foo")))
	e.write(e.path(".foo"), "mine", 0o644)
	r := run("apply", "--yes")
	if r.code != 0 || strings.Contains(r.out, "prune") || e.read(e.path(".foo")) != "mine" {
		t.Errorf("%v", r)
	}
	must(t, os.Remove(plan.ManifestPath(e.home)))
	if r := run("plan"); strings.Contains(r.out, "prune") {
		t.Errorf("no manifest: %v", r)
	}
}

func TestLinkReplacedByRegularFile(t *testing.T) {
	e := newEnv(t)
	src := e.src("home/.zshrc", "repo\n")
	run("apply", "--yes")
	must(t, os.Remove(e.path(".zshrc")))
	e.write(e.path(".zshrc"), "safe-written\n", 0o644)
	if r := run("plan"); r.code != 2 || !strings.Contains(r.out, "-safe-written\n") {
		t.Errorf("plan: %v", r)
	}
	run("apply", "--yes")
	backups, _ := filepath.Glob(filepath.Join(plan.BackupRoot(e.home), "*", ".zshrc"))
	if len(backups) != 1 || e.read(backups[0]) != "safe-written\n" || e.readlink(".zshrc") != src {
		t.Errorf("backups %v, link %q", backups, e.readlink(".zshrc"))
	}
}

func TestCopyMode(t *testing.T) {
	e := newEnv(t)
	e.src("tilde.toml", `copy = ["home/.ssh/config"]`+"\n")
	e.write(filepath.Join(e.repo, "home/.ssh/config"), "Host *\n", 0o600)
	if r := run("apply", "--yes"); r.code != 0 || !strings.Contains(r.out, "copy ~/.ssh/config <- home/.ssh/config") {
		t.Fatalf("%v", r)
	}
	fi, err := os.Lstat(e.path(".ssh/config"))
	must(t, err)
	if !fi.Mode().IsRegular() || fi.Mode().Perm() != 0o600 || e.read(e.path(".ssh/config")) != "Host *\n" {
		t.Errorf("got %v %q", fi.Mode(), e.read(e.path(".ssh/config")))
	}
	e.write(e.path(".ssh/config"), "Host edited\n", 0o600)
	if r := run("plan"); r.code != 2 || !strings.Contains(r.out, "-Host edited\n") || !strings.Contains(r.out, "+Host *\n") {
		t.Errorf("drift: %v", r)
	}
}
