package plan

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jamesjacobson/tilde/internal/glob"
	"github.com/jamesjacobson/tilde/internal/resolve"
)

type env struct {
	t          *testing.T
	repo, home string
	copy       []string
}

func newEnv(t *testing.T) *env {
	return &env{t: t, repo: t.TempDir(), home: t.TempDir()}
}

func (e *env) src(rel, content string) string {
	e.t.Helper()
	p := filepath.Join(e.repo, filepath.FromSlash(rel))
	must(e.t, os.MkdirAll(filepath.Dir(p), 0o755))
	must(e.t, os.WriteFile(p, []byte(content), 0o644))
	return p
}

func (e *env) homePath(rel string) string { return filepath.Join(e.home, filepath.FromSlash(rel)) }

func (e *env) plan() Plan {
	e.t.Helper()
	cp, err := glob.CompileAll(e.copy)
	must(e.t, err)
	r, err := resolve.Resolve(e.repo, e.home, resolve.Options{OS: "linux", Host: "h", Copy: cp})
	must(e.t, err)
	m, err := ReadManifest(e.home)
	must(e.t, err)
	return Compute(Input{Repo: e.repo, Home: e.home, Resolved: r, Manifest: m})
}

func (e *env) apply() Result {
	e.t.Helper()
	res, err := Execute(e.plan(), ExecOptions{})
	must(e.t, err)
	return res
}

func kinds(p Plan) []Kind {
	var ks []Kind
	for _, a := range p.Actions {
		ks = append(ks, a.Kind)
	}
	return ks
}

func only(t *testing.T, p Plan, k Kind) Action {
	t.Helper()
	if len(p.Actions) != 1 || p.Actions[0].Kind != k {
		t.Fatalf("actions = %v, want one %v", kinds(p), k)
	}
	return p.Actions[0]
}

func TestCleanStateEmptyPlan(t *testing.T) {
	e := newEnv(t)
	e.src("home/.zshrc", "z")
	e.apply()
	if p := e.plan(); len(p.Actions) != 0 {
		t.Fatalf("actions after apply = %v, want none", kinds(p))
	}
	if p := Compute(Input{Repo: e.repo, Home: e.home}); len(p.Actions) != 0 {
		t.Fatalf("empty repo: %v", kinds(p))
	}
}

func TestMissingTargetLinks(t *testing.T) {
	e := newEnv(t)
	src := e.src("home/.zshrc", "z")
	a := only(t, e.plan(), Create)
	if a.Mode != resolve.Link || a.Source != src || a.Rel != ".zshrc" {
		t.Errorf("got %+v", a)
	}
}

func TestWrongSymlinkRelinks(t *testing.T) {
	e := newEnv(t)
	src := e.src("home/.zshrc", "z")
	must(t, os.Symlink("/elsewhere", e.homePath(".zshrc")))
	a := only(t, e.plan(), Relink)
	if a.Was != "/elsewhere" {
		t.Errorf("Was = %q", a.Was)
	}
	res := e.apply()
	if dest, _ := os.Readlink(e.homePath(".zshrc")); dest != src {
		t.Errorf("readlink = %q", dest)
	}
	// The old link is kept in the backup, not deleted.
	if dest, _ := os.Readlink(filepath.Join(res.BackupDir, ".zshrc")); dest != "/elsewhere" {
		t.Errorf("backup readlink = %q", dest)
	}
}

func TestTemplateWarnsAndIsNotDeployed(t *testing.T) {
	e := newEnv(t)
	e.src("home/foo.tmpl", "{{x}}")
	a := only(t, e.plan(), Warning)
	if a.SourceRel != "home/foo.tmpl" {
		t.Errorf("got %+v", a)
	}
	e.apply()
	if _, err := os.Lstat(e.homePath("foo.tmpl")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("template deployed (err=%v)", err)
	}
	if _, err := os.Lstat(e.homePath("foo")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("template deployed (err=%v)", err)
	}
}

func TestComputeNeverWrites(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores permissions")
	}
	e := newEnv(t)
	e.src("home/.zshrc", "z")
	e.src("home/.config/nvim/init.lua", "n")
	e.src("home/.bashrc", "b")
	e.src("home/foo.tmpl", "t")
	must(t, os.WriteFile(e.homePath(".bashrc"), []byte("mine"), 0o644))
	must(t, os.Symlink("/x", e.homePath(".vimrc")))
	must(t, os.MkdirAll(filepath.Dir(ManifestPath(e.home)), 0o755))
	must(t, os.WriteFile(ManifestPath(e.home), []byte(".vimrc\n"), 0o644))

	readOnly(t, e.home)
	readOnly(t, e.repo)
	before := snapshot(t, e.home) + snapshot(t, e.repo)
	p := e.plan()
	if got := len(p.Actions); got != 5 {
		t.Errorf("actions = %v, want 5 (2 create, replace, stale warning, tmpl warning)", kinds(p))
	}
	if after := snapshot(t, e.home) + snapshot(t, e.repo); after != before {
		t.Errorf("filesystem changed:\n%s\n%s", before, after)
	}
}

func TestChangedSinceplanAborts(t *testing.T) {
	e := newEnv(t)
	e.src("home/.a", "a")
	e.src("home/.b", "b")
	e.src("home/.c", "c")
	p := e.plan()
	res, err := Execute(p, ExecOptions{BeforeAction: func(a Action) {
		if a.Rel == ".b" {
			must(t, os.WriteFile(e.homePath(".b"), []byte("sneaky"), 0o644))
		}
	}})
	if !errors.Is(err, ErrChanged) || !strings.Contains(err.Error(), "changed since plan: ~/.b") {
		t.Fatalf("err = %v, want 'changed since plan: ~/.b'", err)
	}
	if len(res.Done) != 1 || res.Done[0].Rel != ".a" {
		t.Errorf("done = %v, want only .a", res.Done)
	}
	if _, err := os.Lstat(e.homePath(".c")); !errors.Is(err, fs.ErrNotExist) {
		t.Error(".c was created after the abort")
	}
	if b, _ := os.ReadFile(e.homePath(".b")); string(b) != "sneaky" {
		t.Error(".b was overwritten")
	}
	if _, err := os.Stat(ManifestPath(e.home)); !errors.Is(err, fs.ErrNotExist) {
		t.Error("manifest written after abort")
	}
}

func TestSourceChangedSincePlanAborts(t *testing.T) {
	e := newEnv(t)
	e.copy = []string{"home/.c"}
	src := e.src("home/.c", "c")
	_, err := Execute(e.plan(), ExecOptions{BeforeAction: func(Action) {
		must(t, os.WriteFile(src, []byte("new"), 0o644))
	}})
	if !errors.Is(err, ErrChanged) {
		t.Fatalf("err = %v", err)
	}
}

func TestConflictBackedUp(t *testing.T) {
	e := newEnv(t)
	src := e.src("home/.bashrc", "# repo\n")
	must(t, os.WriteFile(e.homePath(".bashrc"), []byte("X\n"), 0o644))
	a := only(t, e.plan(), Replace)
	if !strings.Contains(a.Diff, "-X\n+# repo\n") {
		t.Errorf("diff:\n%s", a.Diff)
	}
	now := time.Date(2026, 11, 28, 14, 30, 0, 0, time.UTC)
	res, err := Execute(e.plan(), ExecOptions{Now: func() time.Time { return now }})
	must(t, err)
	if want := filepath.Join(BackupRoot(e.home), "20261128T143000Z"); res.BackupDir != want {
		t.Errorf("backup dir = %q, want %q", res.BackupDir, want)
	}
	if b, _ := os.ReadFile(filepath.Join(res.BackupDir, ".bashrc")); string(b) != "X\n" {
		t.Errorf("backup = %q", b)
	}
	if dest, _ := os.Readlink(e.homePath(".bashrc")); dest != src {
		t.Errorf("readlink = %q", dest)
	}
	// A second run in the same second gets its own directory.
	must(t, os.Remove(e.homePath(".bashrc")))
	must(t, os.WriteFile(e.homePath(".bashrc"), []byte("Y\n"), 0o644))
	res2, err := Execute(e.plan(), ExecOptions{Now: func() time.Time { return now }})
	must(t, err)
	if res2.BackupDir != res.BackupDir+"-2" {
		t.Errorf("second backup dir = %q", res2.BackupDir)
	}
}

func TestErrorsBlockExecute(t *testing.T) {
	e := newEnv(t)
	e.src("home/.zshrc", "z")
	e.src("home/.ok", "o")
	must(t, os.Mkdir(e.homePath(".zshrc"), 0o755))
	p := e.plan()
	if p.Count(Error) != 1 || p.Count(Create) != 1 {
		t.Fatalf("actions = %v", kinds(p))
	}
	if _, err := Execute(p, ExecOptions{}); err == nil {
		t.Fatal("want error")
	}
	if _, err := os.Lstat(e.homePath(".ok")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("changes made despite errors")
	}
}

func TestParentIsFileIsError(t *testing.T) {
	e := newEnv(t)
	e.src("home/.local/bin/x", "x")
	must(t, os.WriteFile(e.homePath(".local"), nil, 0o644))
	a := only(t, e.plan(), Error)
	if !strings.Contains(a.Msg, "~/.local is not a directory") {
		t.Errorf("msg = %q", a.Msg)
	}
}

func TestUnreadableSourceIsError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores permissions")
	}
	e := newEnv(t)
	src := e.src("home/.zshrc", "z")
	must(t, os.Chmod(src, 0))
	a := only(t, e.plan(), Error)
	if !strings.Contains(a.Msg, "cannot read source") {
		t.Errorf("msg = %q", a.Msg)
	}
}

func TestCopyMode(t *testing.T) {
	e := newEnv(t)
	e.copy = []string{"home/.ssh/config"}
	src := e.src("home/.ssh/config", "Host *\n")
	must(t, os.Chmod(src, 0o600))
	a := only(t, e.plan(), Create)
	if a.Mode != resolve.Copy {
		t.Fatalf("mode = %v", a.Mode)
	}
	e.apply()
	fi, err := os.Lstat(e.homePath(".ssh/config"))
	must(t, err)
	if !fi.Mode().IsRegular() || fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want regular 0600", fi.Mode())
	}
	if b, _ := os.ReadFile(e.homePath(".ssh/config")); string(b) != "Host *\n" {
		t.Errorf("content = %q", b)
	}
	if p := e.plan(); len(p.Actions) != 0 {
		t.Errorf("copy not up to date: %v", kinds(p))
	}

	must(t, os.WriteFile(e.homePath(".ssh/config"), []byte("Host edited\n"), 0o600))
	a = only(t, e.plan(), Replace)
	if !strings.Contains(a.Diff, "-Host edited\n+Host *\n") {
		t.Errorf("diff:\n%s", a.Diff)
	}

	must(t, os.WriteFile(e.homePath(".ssh/config"), []byte("Host *\n"), 0o644))
	must(t, os.Chmod(e.homePath(".ssh/config"), 0o644))
	a = only(t, e.plan(), Replace)
	if a.Msg != "mode 0644 -> 0600" || a.Diff != "" {
		t.Errorf("got msg %q diff %q", a.Msg, a.Diff)
	}
}

func TestManifestWritten(t *testing.T) {
	e := newEnv(t)
	e.src("home/.zshrc", "z")
	e.src("home/.config/nvim/init.lua", "n")
	e.apply()
	b, err := os.ReadFile(ManifestPath(e.home))
	must(t, err)
	if string(b) != ".config/nvim/init.lua\n.zshrc\n" {
		t.Errorf("manifest = %q", b)
	}
}

func TestPruneNarrowly(t *testing.T) {
	e := newEnv(t)
	foo := e.src("home/.foo", "f")
	e.src("home/.bar", "b")
	e.copy = []string{"home/.cp"}
	e.src("home/.cp", "c")
	e.apply()

	must(t, os.Remove(foo))
	must(t, os.Remove(filepath.Join(e.repo, "home", ".cp")))
	p := e.plan()
	var prune, warn []string
	for _, a := range p.Actions {
		switch a.Kind {
		case Prune:
			prune = append(prune, a.Rel)
		case Warning:
			warn = append(warn, a.Rel)
		default:
			t.Errorf("unexpected %v", a.Kind)
		}
	}
	if strings.Join(prune, ",") != ".foo" || strings.Join(warn, ",") != ".cp" {
		t.Fatalf("prune %v warn %v; want prune .foo, warn .cp", prune, warn)
	}
	e.apply()
	if _, err := os.Lstat(e.homePath(".foo")); !errors.Is(err, fs.ErrNotExist) {
		t.Error(".foo not pruned")
	}
	if _, err := os.Lstat(e.homePath(".cp")); err != nil {
		t.Error("stale copy removed")
	}
	if p := e.plan(); len(p.Actions) != 0 {
		t.Errorf("after prune: %v", kinds(p))
	}
}

func TestPruneSkipsReplacedLinkAndMissingManifest(t *testing.T) {
	e := newEnv(t)
	foo := e.src("home/.foo", "f")
	e.apply()
	must(t, os.Remove(foo))
	must(t, os.Remove(e.homePath(".foo")))
	must(t, os.WriteFile(e.homePath(".foo"), []byte("mine"), 0o644))
	only(t, e.plan(), Warning)

	must(t, os.Remove(ManifestPath(e.home)))
	must(t, os.Remove(e.homePath(".foo")))
	must(t, os.Symlink(foo, e.homePath(".foo")))
	if p := e.plan(); len(p.Actions) != 0 {
		t.Errorf("no manifest, want no pruning: %v", kinds(p))
	}
}

func TestLinkReplacedByFile(t *testing.T) {
	e := newEnv(t)
	src := e.src("home/.zshrc", "repo\n")
	e.apply()
	must(t, os.Remove(e.homePath(".zshrc")))
	must(t, os.WriteFile(e.homePath(".zshrc"), []byte("safe-written\n"), 0o644))
	a := only(t, e.plan(), Replace)
	if !strings.Contains(a.Diff, "-safe-written\n+repo\n") {
		t.Errorf("diff:\n%s", a.Diff)
	}
	res := e.apply()
	if b, _ := os.ReadFile(filepath.Join(res.BackupDir, ".zshrc")); string(b) != "safe-written\n" {
		t.Errorf("backup = %q", b)
	}
	if dest, _ := os.Readlink(e.homePath(".zshrc")); dest != src {
		t.Errorf("readlink = %q", dest)
	}
}

func TestValidRel(t *testing.T) {
	for rel, want := range map[string]bool{
		".zshrc": true, ".config/x": true, "": false, "/etc/passwd": false,
		"../x": false, "..": false, "a/../../x": false, "./a": false,
	} {
		if validRel(rel) != want {
			t.Errorf("validRel(%q) = %v", rel, !want)
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func readOnly(t *testing.T, dir string) {
	t.Helper()
	var dirs []string
	must(t, filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, p)
		}
		return err
	}))
	for _, d := range dirs {
		must(t, os.Chmod(d, 0o555))
	}
	t.Cleanup(func() {
		for _, d := range dirs {
			os.Chmod(d, 0o755)
		}
	})
}

func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	must(t, filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		dest, _ := os.Readlink(p)
		b.WriteString(p + " " + fi.Mode().String() + " " + fi.ModTime().String() + " " + dest + "\n")
		return nil
	}))
	return b.String()
}
