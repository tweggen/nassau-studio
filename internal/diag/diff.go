package diag

import (
	"fmt"
	"strings"
)

const (
	diffContext = 3
	diffLimit   = 60      // lines printed
	diffCells   = 4 << 20 // size of the table for the comparison
)

// Diff returns the first differences between two texts in the unified format, or nothing if they are
// equal.
func Diff(nameA, nameB, a, b string) string {
	if a == b {
		return ""
	}
	ops := compare(splitLines(a), splitLines(b))
	var out strings.Builder
	fmt.Fprintf(&out, "--- %s\n+++ %s\n", nameA, nameB)
	printed := 0
	for i := 0; i < len(ops); {
		if ops[i].kind == ' ' {
			i++
			continue
		}
		start := max(0, i-diffContext)
		end, last := i, i
		for ; end < len(ops) && end-last <= 2*diffContext+1; end++ {
			if ops[end].kind != ' ' {
				last = end
			}
		}
		end = min(len(ops), last+diffContext+1)
		if printed > 0 && printed+end-start > diffLimit {
			out.WriteString("There are more differences below.\n")
			break
		}
		hunk := ops[start:end]
		cut := len(hunk) > diffLimit
		if cut {
			hunk = hunk[:diffLimit]
		}
		countA, countB := 0, 0
		for _, op := range hunk {
			if op.kind != '+' {
				countA++
			}
			if op.kind != '-' {
				countB++
			}
		}
		fmt.Fprintf(&out, "@@ -%s +%s @@\n", span(ops[start].a, countA), span(ops[start].b, countB))
		for _, op := range hunk {
			out.WriteByte(op.kind)
			out.WriteString(strings.TrimSuffix(op.line, "\n") + "\n")
			if !strings.HasSuffix(op.line, "\n") {
				out.WriteString("\\ No newline at end of file\n")
			}
		}
		if cut {
			out.WriteString("There are more differences below.\n")
			break
		}
		printed += len(hunk)
		i = end
	}
	return out.String()
}

// span writes a range the way diff does: the line before it if it is empty.
func span(before, count int) string {
	if count == 0 {
		return fmt.Sprintf("%d,0", before)
	}
	return fmt.Sprintf("%d,%d", before+1, count)
}

type op struct {
	kind byte // ' ', '-' or '+'
	line string
	a, b int // how many lines of each text come before it
}

func splitLines(s string) []string {
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// compare finds the longest common subsequence between the parts that differ. If those are huge, it
// takes them as replaced altogether.
func compare(a, b []string) []op {
	head := 0
	for head < len(a) && head < len(b) && a[head] == b[head] {
		head++
	}
	tail := 0
	for tail < len(a)-head && tail < len(b)-head && a[len(a)-1-tail] == b[len(b)-1-tail] {
		tail++
	}
	var ops []op
	i, j := 0, 0
	same := func() { ops = append(ops, op{' ', a[i], i, j}); i++; j++ }
	for i < head {
		same()
	}
	n, m := len(a)-tail-head, len(b)-tail-head
	common := func(int, int) int { return 0 }
	if (n+1)*(m+1) <= diffCells {
		table := make([]int, (n+1)*(m+1))
		common = func(x, y int) int { return table[x*(m+1)+y] }
		for x := n - 1; x >= 0; x-- {
			for y := m - 1; y >= 0; y-- {
				if a[head+x] == b[head+y] {
					table[x*(m+1)+y] = common(x+1, y+1) + 1
				} else {
					table[x*(m+1)+y] = max(common(x+1, y), common(x, y+1))
				}
			}
		}
	}
	for i < head+n || j < head+m {
		x, y := i-head, j-head
		switch {
		case x < n && y < m && a[i] == b[j]:
			same()
		case y == m || x < n && common(x+1, y) >= common(x, y+1):
			ops = append(ops, op{'-', a[i], i, j})
			i++
		default:
			ops = append(ops, op{'+', b[j], i, j})
			j++
		}
	}
	for i < len(a) {
		same()
	}
	return ops
}
