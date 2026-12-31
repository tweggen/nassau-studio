// Package diag reports problems in input files with their file and line.
package diag

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Pos is a place in an input file. Line counts from 1; 0 means the file as a whole.
type Pos struct {
	File string
	Line int
}

func (p Pos) String() string {
	if p.Line == 0 {
		return p.File
	}
	return fmt.Sprintf("%s:%d", p.File, p.Line)
}

// Problem is one defect at one place.
type Problem struct {
	Pos     Pos
	Message string
}

func (p Problem) Error() string { return p.Pos.String() + ": " + p.Message }

// Problems is the error a phase returns: everything it found, in the order it was found.
type Problems []Problem

func (ps Problems) Error() string {
	lines := make([]string, len(ps))
	for i, p := range ps {
		lines[i] = p.Error()
	}
	return strings.Join(lines, "\n")
}

// List collects problems, so that one run reports all of them. The zero value is ready to use.
// Do not copy a list that is in use.
type List struct {
	problems Problems
	known    map[Problem]bool // the same, so that a long list stays fast
}

// Add records a problem. The same problem at the same place is kept once.
func (l *List) Add(pos Pos, format string, args ...any) {
	p := Problem{Pos: pos, Message: fmt.Sprintf(format, args...)}
	if l.known[p] {
		return
	}
	if l.known == nil {
		l.known = map[Problem]bool{}
	}
	l.known[p] = true
	l.problems = append(l.problems, p)
}

// Err returns nil if nothing was recorded, and otherwise a Problems value. Within a file it is
// ordered by line; the files keep the order in which they first had a problem.
func (l *List) Err() error {
	if len(l.problems) == 0 {
		return nil
	}
	return l.Problems()
}

// Problems returns what was recorded, in the order that Err describes.
func (l *List) Problems() Problems {
	rank := map[string]int{}
	for _, p := range l.problems {
		if _, ok := rank[p.Pos.File]; !ok {
			rank[p.Pos.File] = len(rank)
		}
	}
	sorted := slices.Clone(l.problems)
	slices.SortStableFunc(sorted, func(a, b Problem) int {
		return cmp.Or(
			cmp.Compare(rank[a.Pos.File], rank[b.Pos.File]),
			cmp.Compare(a.Pos.Line, b.Pos.Line),
		)
	})
	return sorted
}
