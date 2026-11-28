package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func load(t *testing.T, content string) (Config, error) {
	t.Helper()
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, FileName), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return Load(repo)
}

func TestNoFile(t *testing.T) {
	c, err := Load(t.TempDir())
	if err != nil || len(c.Copy) != 0 || len(c.Ignore) != 0 {
		t.Fatalf("got %+v, %v; want empty config", c, err)
	}
}

func TestValid(t *testing.T) {
	c, err := load(t, `
copy   = ["home/.ssh/config"]
ignore = ["**/*.swp", "home/.cache/**"]
`)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Copy) != 1 || !c.Copy.Match("home/.ssh/config") {
		t.Errorf("copy = %v", c.Copy)
	}
	if len(c.Ignore) != 2 || !c.Ignore.Match("os/linux/x.swp") {
		t.Errorf("ignore = %v", c.Ignore)
	}
}

func TestErrors(t *testing.T) {
	for _, tc := range []struct{ content, want string }{
		{`cpy = []`, "cpy"},
		{`copy = ["["]`, "copy"},
		{`ignore = ["/abs"]`, "ignore"},
		{`copy = "home/x"`, "copy"},
		{`[section]`, "section"},
		{`copy = [`, FileName},
	} {
		_, err := load(t, tc.content)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: err = %v, want mention of %q", tc.content, err, tc.want)
		}
	}
}
