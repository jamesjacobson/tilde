package deploy

import (
	"os"
	"path/filepath"
	"testing"

	"tilde/internal/resolve"
)

func pair(t *testing.T, repo, home, rel string) resolve.Pair {
	t.Helper()
	src := filepath.Join(repo, "home", rel)
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte(rel), 0o644); err != nil {
		t.Fatal(err)
	}
	return resolve.Pair{Rel: rel, Source: src, Target: filepath.Join(home, rel)}
}

func TestLinkStatuses(t *testing.T) {
	repo, home := t.TempDir(), t.TempDir()
	missing := pair(t, repo, home, ".config/nvim/init.lua")
	correct := pair(t, repo, home, ".zshrc")
	wrongLink := pair(t, repo, home, ".bashrc")
	regular := pair(t, repo, home, ".gitconfig")
	blockedParent := pair(t, repo, home, ".local/bin/x")

	must(t, os.Symlink(correct.Source, correct.Target))
	must(t, os.Symlink("/elsewhere", wrongLink.Target))
	must(t, os.WriteFile(regular.Target, []byte("mine"), 0o600))
	must(t, os.WriteFile(filepath.Join(home, ".local"), nil, 0o644)) // file where a dir is needed

	got := Link([]resolve.Pair{missing, correct, wrongLink, regular, blockedParent})
	want := []Status{Linked, UpToDate, Exists, Exists, Failed}
	for i, o := range got {
		if o.Status != want[i] {
			t.Errorf("%s: status %v (err %v), want %v", o.Pair.Rel, o.Status, o.Err, want[i])
		}
	}
	if got[4].Err == nil {
		t.Error("blocked parent: want an error")
	}

	if dest, _ := os.Readlink(missing.Target); dest != missing.Source {
		t.Errorf("readlink %s = %q, want %q", missing.Target, dest, missing.Source)
	}
	if dest, _ := os.Readlink(wrongLink.Target); dest != "/elsewhere" {
		t.Errorf("wrong link was modified: now %q", dest)
	}
	if b, _ := os.ReadFile(regular.Target); string(b) != "mine" {
		t.Errorf("regular file was modified: %q", b)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
