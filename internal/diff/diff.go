// Package diff produces unified line diffs for plan output.
package diff

import (
	"bytes"
	"fmt"
	"strings"
)

// Context is the number of unchanged lines shown around each change.
const Context = 3

// maxCells bounds the LCS table; larger inputs get a one-line summary.
const maxCells = 4_000_000

// Unified returns a unified diff turning a (named aName) into b (bName), or
// "" if they are equal. Binary or very large inputs get a one-line summary.
func Unified(aName, bName string, a, b []byte) string {
	if bytes.Equal(a, b) {
		return ""
	}
	if isBinary(a) || isBinary(b) {
		return fmt.Sprintf("Binary files %s and %s differ\n", aName, bName)
	}
	al, bl := splitLines(a), splitLines(b)
	if (len(al)+1)*(len(bl)+1) > maxCells {
		return fmt.Sprintf("Files %s and %s differ (too large to show)\n", aName, bName)
	}

	ops := lcs(al, bl)
	var out strings.Builder
	fmt.Fprintf(&out, "--- %s\n+++ %s\n", aName, bName)
	for _, h := range hunks(ops) {
		writeHunk(&out, ops[h[0]:h[1]])
	}
	return out.String()
}

type op struct {
	kind byte // ' ', '-', '+'
	text string
	a, b int // 1-based line numbers before this op in a and b
}

func lcs(a, b []string) []op {
	n, m := len(a), len(b)
	// dp[i][j] = length of LCS of a[i:] and b[j:]
	dp := make([][]int32, n+1)
	for i := range dp {
		dp[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}
	var ops []op
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && a[i] == b[j]:
			ops = append(ops, op{' ', a[i], i + 1, j + 1})
			i++
			j++
		case j == m || (i < n && dp[i+1][j] >= dp[i][j+1]):
			ops = append(ops, op{'-', a[i], i + 1, j + 1})
			i++
		default:
			ops = append(ops, op{'+', b[j], i + 1, j + 1})
			j++
		}
	}
	return ops
}

// hunks returns [start, end) op ranges covering every change plus context.
func hunks(ops []op) [][2]int {
	var hs [][2]int
	for i, o := range ops {
		if o.kind == ' ' {
			continue
		}
		start, end := max(0, i-Context), min(len(ops), i+1+Context)
		if len(hs) > 0 && start <= hs[len(hs)-1][1] {
			hs[len(hs)-1][1] = end
		} else {
			hs = append(hs, [2]int{start, end})
		}
	}
	return hs
}

func writeHunk(w *strings.Builder, ops []op) {
	var na, nb int
	for _, o := range ops {
		if o.kind != '+' {
			na++
		}
		if o.kind != '-' {
			nb++
		}
	}
	fmt.Fprintf(w, "@@ -%s +%s @@\n", rng(ops[0].a, na), rng(ops[0].b, nb))
	for _, o := range ops {
		w.WriteByte(o.kind)
		if s, ok := strings.CutSuffix(o.text, "\n"); ok {
			w.WriteString(s)
			w.WriteByte('\n')
		} else {
			w.WriteString(o.text)
			w.WriteString("\n\\ No newline at end of file\n")
		}
	}
}

func rng(start, count int) string {
	if count == 0 {
		return fmt.Sprintf("%d,0", start-1)
	}
	if count == 1 {
		return fmt.Sprint(start)
	}
	return fmt.Sprintf("%d,%d", start, count)
}

// splitLines splits after each "\n", keeping the terminator so that a missing
// final newline is a difference.
func splitLines(b []byte) []string {
	var lines []string
	for len(b) > 0 {
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			lines = append(lines, string(b))
			break
		}
		lines = append(lines, string(b[:i+1]))
		b = b[i+1:]
	}
	return lines
}

func isBinary(b []byte) bool {
	return bytes.IndexByte(b[:min(len(b), 8000)], 0) >= 0
}
