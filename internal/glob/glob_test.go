package glob

import "testing"

func TestMatch(t *testing.T) {
	for _, tc := range []struct {
		pat, name string
		want      bool
	}{
		{"home/.ssh/config", "home/.ssh/config", true},
		{"home/.ssh/config", "host/x/.ssh/config", false},
		{"**/*.swp", "home/.vimrc.swp", true},
		{"**/*.swp", "os/linux/a/b/x.swp", true},
		{"**/*.swp", "x.swp", true},
		{"**/*.swp", "home/.vimrc", false},
		{"*/.ssh/config", "home/.ssh/config", true},
		{"*/.ssh/config", "host/mbp/.ssh/config", false},
		{"**/.ssh/config", "host/mbp/.ssh/config", true},
		{"home/*", "home/.zshrc", true},
		{"home/*", "home/.config/nvim/init.lua", false},
		{"home/**", "home/.config/nvim/init.lua", true},
		{"home/.config/**/init.lua", "home/.config/init.lua", true},
		{"./home/.zshrc", "home/.zshrc", true},
		{"home/.config/", "home/.config", true},
	} {
		p, err := Compile(tc.pat)
		if err != nil {
			t.Fatalf("Compile(%q): %v", tc.pat, err)
		}
		if got := p.Match(tc.name); got != tc.want {
			t.Errorf("%q.Match(%q) = %v, want %v", tc.pat, tc.name, got, tc.want)
		}
	}
}

func TestCompileErrors(t *testing.T) {
	for _, pat := range []string{"[", "home/[", "/abs", "", "a//b", "../x", "home/../x"} {
		if _, err := Compile(pat); err == nil {
			t.Errorf("Compile(%q): want error", pat)
		}
	}
}

func TestSet(t *testing.T) {
	s, err := CompileAll([]string{"a", "**/b"})
	if err != nil {
		t.Fatal(err)
	}
	if !s.Match("x/b") || !s.Match("a") || s.Match("c") {
		t.Error("Set.Match wrong")
	}
	if _, err := CompileAll([]string{"ok", "["}); err == nil {
		t.Error("want error")
	}
}
