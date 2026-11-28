package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// buildTilde builds the binary into a temp dir and returns its path.
func buildTilde(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "tilde")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}

// TestApplyRefusesWithoutTTY runs the real binary with stdin from /dev/null,
// which is a character device but not a terminal.
func TestApplyRefusesWithoutTTY(t *testing.T) {
	bin := buildTilde(t)
	home := t.TempDir()
	src := filepath.Join(home, ".dotfiles", "home", ".zshrc")
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("z"), 0o644); err != nil {
		t.Fatal(err)
	}

	devnull, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer devnull.Close()
	cmd := exec.Command(bin, "apply")
	cmd.Env = append(os.Environ(), "HOME="+home, "TILDE_DIR=")
	cmd.Stdin = devnull
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err = cmd.Run()
	if code := cmd.ProcessState.ExitCode(); code != 1 {
		t.Errorf("exit %d (%v), want 1", code, err)
	}
	if !strings.Contains(stderr.String(), "refusing to apply without --yes") {
		t.Errorf("stderr: %s", stderr.String())
	}
	if _, err := os.Lstat(filepath.Join(home, ".zshrc")); err == nil {
		t.Error("apply changed the filesystem")
	}
}

// TestReadmeCommandsMatchHelp checks that every command synopsis in
// tilde --help appears in the README's command table, and vice versa.
func TestReadmeCommandsMatchHelp(t *testing.T) {
	out, err := exec.Command(buildTilde(t), "--help").Output()
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	table := strings.ReplaceAll(string(readme), `\|`, "|")

	line := regexp.MustCompile(`(?m)^  (\w+)\s+(.*?)\s{2,}\S`)
	var help []string
	for _, m := range line.FindAllStringSubmatch(string(out), -1) {
		help = append(help, strings.TrimSpace("tilde "+m[1]+" "+m[2]))
	}
	if len(help) != 5 {
		t.Fatalf("parsed %d commands from --help:\n%s", len(help), out)
	}
	for _, h := range help {
		if !strings.Contains(table, "| `"+h+"` |") {
			t.Errorf("README command table lacks `%s`", h)
		}
	}
	rows := regexp.MustCompile("(?m)^\\| `(tilde [^`]+)` \\|").FindAllStringSubmatch(table, -1)
	if len(rows) != len(help) {
		t.Errorf("README table has %d rows, --help has %d commands", len(rows), len(help))
	}
}

// TestReadmeQuickstart runs the README's Quickstart shell block verbatim in a
// temp $HOME with the built binary first in PATH.
func TestReadmeQuickstart(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	bin := buildTilde(t)
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, after, _ := strings.Cut(string(readme), "## Quickstart")
	m := regexp.MustCompile("(?s)```sh\n(.*?)```").FindStringSubmatch(after)
	if m == nil {
		t.Fatal("no sh block under ## Quickstart")
	}
	script := "set -e\n" + m[1]

	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".zshrc"), []byte("# my zshrc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "-c", script)
	cmd.Dir = home
	cmd.Env = append(os.Environ(), "HOME="+home, "TILDE_DIR=", "GIT_CONFIG_NOSYSTEM=1",
		"PATH="+filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("quickstart failed: %v\n%s", err, out)
	}
	if !strings.HasSuffix(string(out), "No changes.\n") {
		t.Errorf("quickstart output should end with the README's promised 'No changes.':\n%s", out)
	}
	dest, _ := os.Readlink(filepath.Join(home, ".zshrc"))
	if dest != filepath.Join(home, ".dotfiles", "home", ".zshrc") {
		t.Errorf("~/.zshrc -> %q", dest)
	}
}

// releaseDir builds a release archive for this machine the way
// .goreleaser.yaml names it, plus checksums.txt, and returns the directory.
func releaseDir(t *testing.T) string {
	t.Helper()
	bin := buildTilde(t)
	dir := t.TempDir()
	archive := "tilde_" + runtime.GOOS + "_" + runtime.GOARCH + ".tar.gz"
	tar := exec.Command("tar", "-czf", filepath.Join(dir, archive), "-C", filepath.Dir(bin), "tilde")
	if out, err := tar.CombinedOutput(); err != nil {
		t.Fatalf("tar: %v\n%s", err, out)
	}
	b, err := os.ReadFile(filepath.Join(dir, archive))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	sums := hex.EncodeToString(sum[:]) + "  " + archive + "\n" + strings.Repeat("0", 64) + "  other.tar.gz\n"
	if err := os.WriteFile(filepath.Join(dir, "checksums.txt"), []byte(sums), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func runInstall(t *testing.T, env []string, args ...string) (string, error) {
	t.Helper()
	sh := "/bin/sh"
	if p, err := exec.LookPath("dash"); err == nil {
		sh = p // stricter POSIX shell, closer to a minimal system
	}
	cmd := exec.Command(sh, append([]string{"install.sh"}, args...)...)
	cmd.Env = env
	cmd.Stdin = nil // not a terminal
	// A new session has no controlling terminal, so install.sh cannot open
	// /dev/tty and prompt even when the tests run from a terminal.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestInstallScript(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl not installed")
	}
	rel := releaseDir(t)
	home := t.TempDir()
	env := append(os.Environ(), "HOME="+home, "TILDE_BASE_URL=file://"+rel)

	out, err := runInstall(t, env)
	if err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	installed := filepath.Join(home, ".local", "bin", "tilde")
	if v, err := exec.Command(installed, "--help").Output(); err != nil || !strings.Contains(string(v), "Usage: tilde") {
		t.Errorf("installed binary: %v\n%s", err, v)
	}
	if !strings.Contains(out, "is not in your PATH") {
		t.Errorf("no PATH hint:\n%s", out)
	}

	// Tampered archive.
	archive := filepath.Join(rel, "tilde_"+runtime.GOOS+"_"+runtime.GOARCH+".tar.gz")
	f, err := os.OpenFile(archive, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.Write([]byte("tampered"))
	f.Close()
	out, err = runInstall(t, env)
	if err == nil || !strings.Contains(out, "checksum mismatch") {
		t.Errorf("tampered: err=%v\n%s", err, out)
	}
}

func TestInstallScriptNeedsGitForInit(t *testing.T) {
	env := []string{"HOME=" + t.TempDir(), "PATH=" + t.TempDir(), "TILDE_BASE_URL=file:///nowhere"}
	out, err := runInstall(t, env, "https://example.invalid/dotfiles.git")
	if err == nil || !strings.Contains(out, "git is required") {
		t.Errorf("err=%v\n%s", err, out)
	}
}

func TestInstallScriptBootstrap(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl not installed")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	rel := releaseDir(t)
	work := t.TempDir()
	if err := os.MkdirAll(filepath.Join(work, "home"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "home", ".zshrc"), []byte("z\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"-C", work, "init", "-q"}, {"-C", work, "add", "-A"},
		{"-C", work, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "x"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	home := t.TempDir()
	env := append(os.Environ(), "HOME="+home, "TILDE_DIR=", "GIT_CONFIG_NOSYSTEM=1", "TILDE_BASE_URL=file://"+rel)

	// Without a terminal and without --yes, the plan is shown but not applied.
	out, err := runInstall(t, env, "file://"+work)
	if err == nil || !strings.Contains(out, "link ~/.zshrc -> home/.zshrc") || !strings.Contains(out, "refusing to apply without --yes") {
		t.Errorf("no --yes: err=%v\n%s", err, out)
	}
	os.RemoveAll(filepath.Join(home, ".dotfiles"))

	out, err = runInstall(t, env, "file://"+work, "--yes")
	if err != nil {
		t.Fatalf("--yes: %v\n%s", err, out)
	}
	if dest, _ := os.Readlink(filepath.Join(home, ".zshrc")); dest != filepath.Join(home, ".dotfiles", "home", ".zshrc") {
		t.Errorf("~/.zshrc -> %q\n%s", dest, out)
	}
}
