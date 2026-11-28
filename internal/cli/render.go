package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/jamesjacobson/tilde/internal/plan"
	"github.com/jamesjacobson/tilde/internal/resolve"
)

// render prints p grouped as changes, conflicts, errors and warnings, then a
// summary line.
func render(w io.Writer, p plan.Plan) {
	tp := func(path string) string { return plan.TildePath(path, p.Home) }
	var changes, conflicts, errs, warns []string

	for _, a := range p.Actions {
		arrow := "->"
		verb := "link"
		if a.Mode == resolve.Copy {
			arrow, verb = "<-", "copy"
		}
		switch a.Kind {
		case plan.Create:
			changes = append(changes, fmt.Sprintf("%s %s %s %s", verb, tp(a.Target), arrow, a.SourceRel))
		case plan.Relink:
			if a.Mode == resolve.Copy {
				changes = append(changes, fmt.Sprintf("copy %s <- %s (replaces link -> %s)", tp(a.Target), a.SourceRel, a.Was))
			} else {
				changes = append(changes, fmt.Sprintf("relink %s -> %s (was -> %s)", tp(a.Target), a.SourceRel, a.Was))
			}
		case plan.Prune:
			changes = append(changes, fmt.Sprintf("prune %s (no longer in the repo; was -> %s)", tp(a.Target), a.Was))
		case plan.Replace:
			verb := "replace"
			if a.Mode == resolve.Copy {
				verb = "update"
			}
			line := fmt.Sprintf("%s %s %s %s", verb, tp(a.Target), arrow, a.SourceRel)
			if a.Msg != "" {
				line += " (" + a.Msg + ")"
			}
			if a.Diff != "" {
				line += "\n" + indent(a.Diff, "    ")
			}
			conflicts = append(conflicts, line)
		case plan.Error:
			errs = append(errs, subject(a, p.Home)+": "+a.Msg)
		case plan.Warning:
			warns = append(warns, subject(a, p.Home)+": "+a.Msg)
		}
	}

	section(w, "Changes:", changes)
	section(w, "Conflicts (current files are moved to "+tp(plan.BackupRoot(p.Home))+"/<time>/ first):", conflicts)
	section(w, "Errors (apply will not run):", errs)
	section(w, "Warnings:", warns)

	if len(changes)+len(conflicts) == 0 && len(errs) == 0 {
		fmt.Fprintln(w, "No changes.")
		return
	}
	fmt.Fprintf(w, "Plan: %s, %s, %s, %s.\n",
		count(len(changes), "change"), count(len(conflicts), "conflict"),
		count(len(errs), "error"), count(len(warns), "warning"))
}

// subject names what an error or warning is about: the target if it has
// one, otherwise the repo path.
func subject(a plan.Action, home string) string {
	if a.Target != "" {
		return plan.TildePath(a.Target, home)
	}
	return a.SourceRel
}

func section(w io.Writer, title string, lines []string) {
	if len(lines) == 0 {
		return
	}
	fmt.Fprintln(w, title)
	for _, l := range lines {
		fmt.Fprintln(w, "  "+l)
	}
	fmt.Fprintln(w)
}

func indent(s, prefix string) string {
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	for i, l := range lines {
		lines[i] = prefix + l
	}
	return strings.Join(lines, "\n")
}

func count(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
