package cli

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func run(args ...string) (code int, stdout, stderr string) {
	var o, e bytes.Buffer
	code = Run(args, &o, &e)
	return code, o.String(), e.String()
}

// listedCommands extracts command names from the "Commands:" section.
func listedCommands(usage string) []string {
	_, section, ok := strings.Cut(usage, "Commands:\n")
	if !ok {
		return nil
	}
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
		code, out, _ := run(arg)
		if code != 0 {
			t.Errorf("tilde %s: exit %d, want 0", arg, code)
		}
		if got := listedCommands(out); !slices.Equal(got, want) {
			t.Errorf("tilde %s lists %v, want %v", arg, got, want)
		}
		if n := strings.Count(out, "Usage:"); n != 1 {
			t.Errorf("tilde %s printed usage %d times, want 1", arg, n)
		}
	}
}

func TestUnknownCommandExits1WithUsage(t *testing.T) {
	code, out, errOut := run("bogus")
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if out != "" {
		t.Errorf("unexpected stdout: %q", out)
	}
	if !strings.Contains(errOut, `unknown command "bogus"`) || !strings.Contains(errOut, "Usage: tilde") {
		t.Errorf("stderr missing error or usage:\n%s", errOut)
	}
}

func TestNoArgsExits1WithUsage(t *testing.T) {
	code, _, errOut := run()
	if code != 1 || !strings.Contains(errOut, "Usage: tilde") {
		t.Errorf("exit %d, stderr %q; want 1 and usage", code, errOut)
	}
}

func TestStubsNotImplemented(t *testing.T) {
	for _, name := range []string{"plan", "adopt", "which"} {
		code, _, errOut := run(name)
		if code != 1 || !strings.Contains(errOut, "not implemented") {
			t.Errorf("tilde %s: exit %d, stderr %q; want 1 and 'not implemented'", name, code, errOut)
		}
	}
}
