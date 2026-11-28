package platform

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestOS(t *testing.T) {
	got, err := OS()
	if err != nil {
		t.Fatal(err)
	}
	if got != runtime.GOOS {
		t.Errorf("OS() = %q, want %q", got, runtime.GOOS)
	}
	if _, err := detectOS("windows"); err == nil || err.Error() != "unsupported OS: windows" {
		t.Errorf("windows: err = %v, want 'unsupported OS: windows'", err)
	}
}

func writeHostFile(t *testing.T, home, content string) {
	t.Helper()
	p := filepath.Join(home, HostFile)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestHost(t *testing.T) {
	hostname := func() (string, error) { return "box.example.com", nil }
	for _, tc := range []struct {
		name    string
		file    *string
		want    string
		wantErr bool
	}{
		{name: "no file", want: "box"},
		{name: "override", file: ptr("work-mbp\n"), want: "work-mbp"},
		{name: "empty file", file: ptr(""), want: "box"},
		{name: "whitespace file", file: ptr("  \n"), want: "box"},
		{name: "slash", file: ptr("a/b"), wantErr: true},
		{name: "dotdot", file: ptr(".."), wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			if tc.file != nil {
				writeHostFile(t, home, *tc.file)
			}
			got, err := detectHost(home, hostname)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("got %q, want error", got)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestHostnameError(t *testing.T) {
	_, err := detectHost(t.TempDir(), func() (string, error) { return "", errors.New("boom") })
	if err == nil {
		t.Fatal("want error")
	}
}

func TestHostReal(t *testing.T) {
	if _, err := Host(t.TempDir()); err != nil {
		t.Fatal(err)
	}
}

func TestRepoDirPrecedence(t *testing.T) {
	home := t.TempDir()
	t.Setenv("TILDE_DIR", "")

	check := func(flag, want string) {
		t.Helper()
		got, err := RepoDir(flag, home)
		if err != nil || got != want {
			t.Errorf("RepoDir(%q) = %q, %v; want %q", flag, got, err, want)
		}
	}

	check("", filepath.Join(home, ".dotfiles"))

	if err := RecordRepoDir(filepath.Join(home, "recorded"), home); err != nil {
		t.Fatal(err)
	}
	check("", filepath.Join(home, "recorded"))

	t.Setenv("TILDE_DIR", filepath.Join(home, "env"))
	check("", filepath.Join(home, "env"))

	check(filepath.Join(home, "flag"), filepath.Join(home, "flag"))
	check("~/tilde-flag", filepath.Join(home, "tilde-flag"))
}

func TestRecordDefaultWritesNothing(t *testing.T) {
	home := t.TempDir()
	if err := RecordRepoDir(filepath.Join(home, ".dotfiles"), home); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, DirFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("dir file written for default location (err=%v)", err)
	}
}

func ptr(s string) *string { return &s }
