package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixtureRepo creates a repo with home/.zshrc and home/.config/nvim/init.lua.
func fixtureRepo(t *testing.T, dir string) {
	t.Helper()
	for _, rel := range []string{".zshrc", ".config/nvim/init.lua"} {
		p := filepath.Join(dir, "home", rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("# "+rel+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestApplyCreatesLinksAndIsIdempotent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	repo := t.TempDir()
	fixtureRepo(t, repo)

	code, out, errOut := run("apply", "--dir", repo)
	if code != 0 {
		t.Fatalf("first apply: exit %d\n%s%s", code, out, errOut)
	}
	for _, rel := range []string{".zshrc", ".config/nvim/init.lua"} {
		dest, err := os.Readlink(filepath.Join(home, rel))
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		if want := filepath.Join(repo, "home", rel); dest != want {
			t.Errorf("readlink ~/%s = %q, want %q", rel, dest, want)
		}
	}
	if !strings.Contains(out, "2 linked") {
		t.Errorf("first apply output:\n%s", out)
	}

	before := snapshot(t, home)
	code, out, errOut = run("apply", "--dir", repo)
	if code != 0 {
		t.Fatalf("second apply: exit %d\n%s%s", code, out, errOut)
	}
	if !strings.Contains(out, "0 linked, 2 up to date") || strings.Contains(out, "link ") {
		t.Errorf("second apply should change nothing:\n%s", out)
	}
	if after := snapshot(t, home); after != before {
		t.Errorf("home changed on second apply:\nbefore %s\nafter  %s", before, after)
	}
}

func TestApplyLeavesExistingFileUntouched(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	repo := t.TempDir()
	fixtureRepo(t, repo)
	zshrc := filepath.Join(home, ".zshrc")
	if err := os.WriteFile(zshrc, []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fi0, _ := os.Lstat(zshrc)

	code, _, errOut := run("apply", "--dir", repo)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	fi, err := os.Lstat(zshrc)
	if err != nil || !fi.Mode().IsRegular() || fi.Mode() != fi0.Mode() || !fi.ModTime().Equal(fi0.ModTime()) {
		t.Errorf("~/.zshrc was modified: %v %v", fi, err)
	}
	if b, _ := os.ReadFile(zshrc); string(b) != "mine\n" {
		t.Errorf("~/.zshrc content changed: %q", b)
	}
	if !strings.Contains(errOut, "skip  ~/.zshrc") {
		t.Errorf("conflict not reported:\n%s", errOut)
	}
}

func TestApplyDefaultsToDotfilesDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	fixtureRepo(t, filepath.Join(home, ".dotfiles"))

	if code, _, errOut := run("apply"); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if _, err := os.Readlink(filepath.Join(home, ".zshrc")); err != nil {
		t.Error(err)
	}
}

func TestApplyMissingRepo(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	code, _, errOut := run("apply")
	if code != 1 || !strings.Contains(errOut, "not a directory") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

// snapshot describes every entry under dir: path, mode and link target.
func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		dest, _ := os.Readlink(p)
		b.WriteString(p + " " + fi.Mode().String() + " " + dest + "\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}
